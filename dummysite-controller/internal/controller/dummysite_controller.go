package controller

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"

	webv1alpha1 "dummysite-controller/api/v1alpha1"
)

const (
	controllerName = "dummysite-controller"
	finalizerName  = "dummysite.web.example.com/finalizer"
)

// DummySiteReconciler reconciles a DummySite object
type DummySiteReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Recorder record.EventRecorder
}

//+kubebuilder:rbac:groups=web.example.com,resources=dummysites,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=web.example.com,resources=dummysites/status,verbs=get;update;patch
//+kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="",resources=configmaps;services,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="",resources=events,verbs=create;patch
//+kubebuilder:rbac:groups=gateway.networking.k8s.io,resources=httproutes,verbs=get;list;watch;create;update;patch;delete

// Reconcile is part of the main kubernetes reconciliation loop
func (r *DummySiteReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	l := log.FromContext(ctx).WithValues("dummysite", req.NamespacedName)

	var dummySite webv1alpha1.DummySite
	if err := r.Get(ctx, req.NamespacedName, &dummySite); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// Handle finalizer for cleanup on deletion
	if !dummySite.DeletionTimestamp.IsZero() {
		if containsString(dummySite.Finalizers, finalizerName) {
			l.Info("Deleting resources for DummySite")
			r.deleteResources(ctx, dummySite.Namespace, dummySite.Name)
			dummySite.Finalizers = removeString(dummySite.Finalizers, finalizerName)
			if err := r.Update(ctx, &dummySite); err != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{}, nil
	}

	// Add finalizer if it doesn't exist
	if !containsString(dummySite.Finalizers, finalizerName) {
		dummySite.Finalizers = append(dummySite.Finalizers, finalizerName)
		if err := r.Update(ctx, &dummySite); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}

	// Check if we already processed this URL
	if dummySite.Status.WebsiteUrl == dummySite.Spec.WebsiteUrl &&
		r.hasCondition(dummySite.Status.Conditions, string(webv1alpha1.ConditionTypeReady), "True") {
		l.Info("DummySite already processed, nothing to do")
		return ctrl.Result{}, nil
	}

	// Fetch HTML from the website
	l.Info("Fetching website", "url", dummySite.Spec.WebsiteUrl)
	html, err := r.fetchHTML(dummySite.Spec.WebsiteUrl)
	if err != nil {
		l.Error(err, "Failed to fetch website")
		r.Recorder.Event(&dummySite, corev1.EventTypeWarning, "FetchFailed",
			fmt.Sprintf("Failed to fetch website: %v", err))

		// Update status to reflect error
		dummySite.Status.Status = "Error"
		dummySite.Status.Conditions = []webv1alpha1.DummySiteCondition{
			{
				Type:    webv1alpha1.ConditionTypeReady,
				Status:  "False",
				Reason:  "FetchFailed",
				Message: err.Error(),
			},
		}
		if err := r.Status().Update(ctx, &dummySite); err != nil {
			l.Error(err, "Failed to update status")
			return ctrl.Result{RequeueAfter: 30 * time.Second}, err
		}
		return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
	}

	// Create or update resources
	l.Info("Creating/updating resources")
	if err := r.createOrUpdateResources(ctx, &dummySite, html); err != nil {
		l.Error(err, "Failed to create/update resources")
		r.Recorder.Event(&dummySite, corev1.EventTypeWarning, "ResourceCreationFailed",
			fmt.Sprintf("Failed to create resources: %v", err))
		return ctrl.Result{RequeueAfter: 10 * time.Second}, err
	}

	// Update status
	now := metav1.Now()
	dummySite.Status.WebsiteUrl = dummySite.Spec.WebsiteUrl
	dummySite.Status.Status = "Active"
	dummySite.Status.CreatedAt = &now
	dummySite.Status.Conditions = []webv1alpha1.DummySiteCondition{
		{
			Type:   webv1alpha1.ConditionTypeReady,
			Status: "True",
			Reason: "ResourcesCreated",
			Message: fmt.Sprintf("Website %s is being served", dummySite.Spec.WebsiteUrl),
		},
	}
	if err := r.Status().Update(ctx, &dummySite); err != nil {
		l.Error(err, "Failed to update status")
		return ctrl.Result{}, err
	}

	l.Info("Successfully created/updated resources for DummySite")
	r.Recorder.Event(&dummySite, corev1.EventTypeNormal, "ResourcesCreated",
		fmt.Sprintf("Resources created for website: %s", dummySite.Spec.WebsiteUrl))
	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *DummySiteReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&webv1alpha1.DummySite{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.ConfigMap{}).
		Owns(&corev1.Service{}).
		Named(controllerName).
		Complete(r)
}

// Helper functions

func (r *DummySiteReconciler) hasCondition(conditions []webv1alpha1.DummySiteCondition, conditionType string, status string) bool {
	for _, c := range conditions {
		if string(c.Type) == conditionType && c.Status == status {
			return true
		}
	}
	return false
}

func (r *DummySiteReconciler) resourcesExist(conditions []webv1alpha1.DummySiteCondition) bool {
	return len(conditions) > 0
}

func (r *DummySiteReconciler) createOrUpdateResources(ctx context.Context, dummySite *webv1alpha1.DummySite, html string) error {
	if r.resourcesExist(dummySite.Status.Conditions) {
		// Resources exist, just update ConfigMap
		if err := r.updateConfigMap(ctx, dummySite, html); err != nil {
			return err
		}
		return nil
	}

	// Create all resources
	if err := r.createConfigMap(ctx, dummySite, html); err != nil {
		return fmt.Errorf("failed to create ConfigMap: %w", err)
	}
	if err := r.createDeployment(ctx, dummySite); err != nil {
		return fmt.Errorf("failed to create Deployment: %w", err)
	}
	if err := r.createService(ctx, dummySite); err != nil {
		return fmt.Errorf("failed to create Service: %w", err)
	}
	if err := r.createHTTPRoute(ctx, dummySite); err != nil {
		return fmt.Errorf("failed to create HTTPRoute: %w", err)
	}
	return nil
}

func (r *DummySiteReconciler) createConfigMap(ctx context.Context, dummySite *webv1alpha1.DummySite, html string) error {
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      dummySite.Name + "-config",
			Namespace: dummySite.Namespace,
			OwnerReferences: []metav1.OwnerReference{
				{
					APIVersion: "web.example.com/v1alpha1",
					Kind:       "DummySite",
					Name:       dummySite.Name,
					UID:        dummySite.UID,
					Controller: boolPtr(true),
				},
			},
		},
		Data: map[string]string{
			"index.html": html,
		},
	}
	return r.Create(ctx, cm)
}

func (r *DummySiteReconciler) updateConfigMap(ctx context.Context, dummySite *webv1alpha1.DummySite, html string) error {
	cm := &corev1.ConfigMap{}
	if err := r.Get(ctx, client.ObjectKey{
		Namespace: dummySite.Namespace,
		Name:      dummySite.Name + "-config",
	}, cm); err != nil {
		// ConfigMap not found, create it
		return r.createConfigMap(ctx, dummySite, html)
	}
	cm.Data["index.html"] = html
	return r.Update(ctx, cm)
}

func (r *DummySiteReconciler) createDeployment(ctx context.Context, dummySite *webv1alpha1.DummySite) error {
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      dummySite.Name + "-deployment",
			Namespace: dummySite.Namespace,
			OwnerReferences: []metav1.OwnerReference{
				{
					APIVersion: "web.example.com/v1alpha1",
					Kind:       "DummySite",
					Name:       dummySite.Name,
					UID:        dummySite.UID,
					Controller: boolPtr(true),
				},
			},
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: int32Ptr(1),
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app": dummySite.Name,
				},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app": dummySite.Name,
					},
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name:  "nginx",
							Image: "nginx:alpine",
							Ports: []corev1.ContainerPort{
								{ContainerPort: 80},
							},
							VolumeMounts: []corev1.VolumeMount{
								{
									Name:      "html-volume",
									MountPath: "/usr/share/nginx/html",
								},
							},
						},
					},
					Volumes: []corev1.Volume{
						{
							Name: "html-volume",
							VolumeSource: corev1.VolumeSource{
								ConfigMap: &corev1.ConfigMapVolumeSource{
									LocalObjectReference: corev1.LocalObjectReference{
										Name: dummySite.Name + "-config",
									},
									Items: []corev1.KeyToPath{
										{
											Key:  "index.html",
											Path: "index.html",
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}
	return r.Create(ctx, deployment)
}

func (r *DummySiteReconciler) createService(ctx context.Context, dummySite *webv1alpha1.DummySite) error {
	service := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      dummySite.Name + "-service",
			Namespace: dummySite.Namespace,
			OwnerReferences: []metav1.OwnerReference{
				{
					APIVersion: "web.example.com/v1alpha1",
					Kind:       "DummySite",
					Name:       dummySite.Name,
					UID:        dummySite.UID,
					Controller: boolPtr(true),
				},
			},
		},
		Spec: corev1.ServiceSpec{
			Selector: map[string]string{
				"app": dummySite.Name,
			},
			Ports: []corev1.ServicePort{
				{
					Port:       80,
					TargetPort: intstr.FromInt(80),
				},
			},
			Type: corev1.ServiceTypeClusterIP,
		},
	}
	return r.Create(ctx, service)
}

func (r *DummySiteReconciler) createHTTPRoute(ctx context.Context, dummySite *webv1alpha1.DummySite) error {
	ns := gatewayv1.Namespace("envoy-gateway-system")
	matchType := gatewayv1.PathMatchPathPrefix
	port := gatewayv1.PortNumber(80)

	httpRoute := &gatewayv1.HTTPRoute{
		ObjectMeta: metav1.ObjectMeta{
			Name:      dummySite.Name + "-httproute",
			Namespace: dummySite.Namespace,
			OwnerReferences: []metav1.OwnerReference{
				{
					APIVersion: "web.example.com/v1alpha1",
					Kind:       "DummySite",
					Name:       dummySite.Name,
					UID:        dummySite.UID,
					Controller: boolPtr(true),
				},
			},
		},
		Spec: gatewayv1.HTTPRouteSpec{
			CommonRouteSpec: gatewayv1.CommonRouteSpec{
				ParentRefs: []gatewayv1.ParentReference{
					{
						Name:      gatewayv1.ObjectName("eg"),
						Namespace: &ns,
					},
				},
			},
			Rules: []gatewayv1.HTTPRouteRule{
				{
					Matches: []gatewayv1.HTTPRouteMatch{
						{
							Path: &gatewayv1.HTTPPathMatch{
								Type:  &matchType,
								Value: ptrString("/dummysite"),
							},
						},
					},
					BackendRefs: []gatewayv1.HTTPBackendRef{
						{
							BackendRef: gatewayv1.BackendRef{
								BackendObjectReference: gatewayv1.BackendObjectReference{
									Name: gatewayv1.ObjectName(dummySite.Name + "-service"),
									Port: &port,
								},
							},
						},
					},
				},
			},
		},
	}
	return r.Create(ctx, httpRoute)
}

func (r *DummySiteReconciler) deleteResources(ctx context.Context, namespace string, name string) error {
	// Delete ConfigMap
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name + "-config",
			Namespace: namespace,
		},
	}
	_ = r.Delete(ctx, cm)

	// Delete Deployment
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name + "-deployment",
			Namespace: namespace,
		},
	}
	_ = r.Delete(ctx, dep)

	// Delete Service
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name + "-service",
			Namespace: namespace,
		},
	}
	_ = r.Delete(ctx, svc)

	// Delete HTTPRoute
	httpRoute := &gatewayv1.HTTPRoute{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name + "-httproute",
			Namespace: namespace,
		},
	}
	_ = r.Delete(ctx, httpRoute)

	return nil
}

func (r *DummySiteReconciler) fetchHTML(url string) (string, error) {
	client := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("too many redirects")
			}
			return nil
		},
	}

	resp, err := client.Get(url)
	if err != nil {
		return "", fmt.Errorf("failed to fetch URL: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response body: %w", err)
	}

	return string(body), nil
}

// Helper functions for slices and pointers

func containsString(slice []string, s string) bool {
	for _, item := range slice {
		if item == s {
			return true
		}
	}
	return false
}

func removeString(slice []string, s string) []string {
	result := []string{}
	for _, item := range slice {
		if item == s {
			continue
		}
		result = append(result, item)
	}
	return result
}

func boolPtr(b bool) *bool {
	return &b
}

func int32Ptr(i int32) *int32 {
	return &i
}

func ptrString(s string) *string {
	return &s
}
