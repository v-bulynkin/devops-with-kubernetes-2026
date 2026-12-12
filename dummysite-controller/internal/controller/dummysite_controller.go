package controller

import (
	"context"
	"crypto/sha256"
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
	controllerName     = "dummysite-controller"
	finalizerName      = "dummysite.web.example.com/finalizer"
	defaultRoutePrefix = "/dummysite"

	// Version is logged at startup so you can verify which image is actually
	// running in the cluster (kubectl logs deploy/dummysite-controller).
	// Keep in sync with the image tag in config/manager/manager.yaml and the Makefile.
	Version = "v5"
)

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

func (r *DummySiteReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	l := log.FromContext(ctx).WithValues("dummysite", req.NamespacedName)

	var ds webv1alpha1.DummySite
	if err := r.Get(ctx, req.NamespacedName, &ds); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// Deletion
	if !ds.DeletionTimestamp.IsZero() {
		if containsString(ds.Finalizers, finalizerName) {
			r.deleteResources(ctx, ds.Namespace, ds.Name)
			ds.Finalizers = removeString(ds.Finalizers, finalizerName)
			_ = r.Update(ctx, &ds)
		}
		return ctrl.Result{}, nil
	}

	// Add finalizer
	if !containsString(ds.Finalizers, finalizerName) {
		ds.Finalizers = append(ds.Finalizers, finalizerName)
		if err := r.Update(ctx, &ds); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}

	// Resolve routePrefix (default if empty)
	routePrefix := ds.Spec.RoutePrefix
	if routePrefix == "" {
		routePrefix = defaultRoutePrefix
	}

	// Already done with same config?
	if ds.Status.WebsiteUrl == ds.Spec.WebsiteUrl &&
		ds.Status.RoutePrefix == routePrefix &&
		r.hasCondition(ds.Status.Conditions, string(webv1alpha1.ConditionTypeReady), "True") {
		return ctrl.Result{}, nil
	}

	prefixChanged := ds.Status.RoutePrefix != "" && ds.Status.RoutePrefix != routePrefix

	// Fetch HTML
	html, err := r.fetchHTML(ds.Spec.WebsiteUrl)
	if err != nil {
		l.Error(err, "Failed to fetch website")
		ds.Status.Status = "Error"
		ds.Status.Conditions = []webv1alpha1.DummySiteCondition{
			{Type: webv1alpha1.ConditionTypeReady, Status: "False", Reason: "FetchFailed", Message: err.Error()},
		}
		_ = r.Status().Update(ctx, &ds)
		return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
	}

	// Create / update resources
	if err := r.reconcileResources(ctx, &ds, html, routePrefix, prefixChanged); err != nil {
		l.Error(err, "Failed to create/update resources")
		return ctrl.Result{RequeueAfter: 10 * time.Second}, err
	}

	// Success status
	now := metav1.Now()
	ds.Status.WebsiteUrl = ds.Spec.WebsiteUrl
	ds.Status.RoutePrefix = routePrefix
	ds.Status.Status = "Active"
	ds.Status.CreatedAt = &now
	ds.Status.Conditions = []webv1alpha1.DummySiteCondition{
		{Type: webv1alpha1.ConditionTypeReady, Status: "True", Reason: "ResourcesCreated",
			Message: fmt.Sprintf("Website %s served at %s", ds.Spec.WebsiteUrl, routePrefix)},
	}
	if err := r.Status().Update(ctx, &ds); err != nil {
		return ctrl.Result{}, err
	}
	r.Recorder.Event(&ds, corev1.EventTypeNormal, "ResourcesCreated",
		fmt.Sprintf("Website %s served at %s", ds.Spec.WebsiteUrl, routePrefix))
	return ctrl.Result{}, nil
}

func (r *DummySiteReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&webv1alpha1.DummySite{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.ConfigMap{}).
		Owns(&corev1.Service{}).
		Named(controllerName).
		Complete(r)
}

// ---- reconcile helpers ----

func (r *DummySiteReconciler) reconcileResources(ctx context.Context, ds *webv1alpha1.DummySite, html, routePrefix string, prefixChanged bool) error {
	// Always update HTML ConfigMap
	if err := r.upsertConfigMap(ctx, ds, "html", map[string]string{"index.html": html}); err != nil {
		return fmt.Errorf("html configmap: %w", err)
	}
	// Always update nginx config. Its checksum is annotated on the nginx pod
	// template so that a changed prefix (which changes the config) triggers a
	// rollout — subPath volume mounts are not updated in a running pod.
	nginxConf := nginxConfigFor(routePrefix)
	if err := r.upsertConfigMap(ctx, ds, "nginx-config", map[string]string{"default.conf": nginxConf}); err != nil {
		return fmt.Errorf("nginx config: %w", err)
	}
	// Deployment (always upsert; checksum annotation forces a rollout on change)
	if err := r.upsertDeployment(ctx, ds, fmt.Sprintf("%x", sha256.Sum256([]byte(nginxConf)))); err != nil {
		return fmt.Errorf("deployment: %w", err)
	}
	// Service
	if prefixChanged || !r.resourcesExist(ds.Status.Conditions) {
		if err := r.upsertService(ctx, ds); err != nil {
			return fmt.Errorf("service: %w", err)
		}
	}
	// HTTPRoute
	if prefixChanged || !r.resourcesExist(ds.Status.Conditions) {
		if err := r.upsertHTTPRoute(ctx, ds, routePrefix); err != nil {
			return fmt.Errorf("httproute: %w", err)
		}
	}
	return nil
}

// ---- upsert helpers (create if missing, update if exists) ----

func (r *DummySiteReconciler) upsertConfigMap(ctx context.Context, ds *webv1alpha1.DummySite, suffix string, data map[string]string) error {
	name := ds.Name + "-" + suffix
	existing := &corev1.ConfigMap{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: ds.Namespace, Name: name}, existing); err == nil {
		existing.Data = data
		return r.Update(ctx, existing)
	}
	return r.Create(ctx, &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name, Namespace: ds.Namespace,
			OwnerReferences: ownerRef(ds),
		},
		Data: data,
	})
}

// nginxConfigFor generates the minimal server block that serves the mirrored
// page under the route prefix. Envoy Gateway forwards the original path
// (PathPrefix match), so nginx receives e.g. /dummysite or /dummysite/foo —
// both are rewritten to the single index.html. If the gateway also applies the
// URLRewrite filter and strips the prefix, nginx receives "/" and serves
// index.html via the server-level root/index directives, so both setups work.
func nginxConfigFor(routePrefix string) string {
	return fmt.Sprintf(`server {
    listen 80;

    root /usr/share/nginx/html;
    index index.html;

    location %s {
        rewrite ^%s(/.*)?$ /index.html break;
    }
}
`, routePrefix, routePrefix)
}

func (r *DummySiteReconciler) upsertDeployment(ctx context.Context, ds *webv1alpha1.DummySite, configChecksum string) error {
	name := ds.Name + "-deployment"
	newDep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ds.Namespace, OwnerReferences: ownerRef(ds)},
		Spec: appsv1.DeploymentSpec{
			Replicas: int32Ptr(1),
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": ds.Name}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels:      map[string]string{"app": ds.Name},
					Annotations: map[string]string{"dummysite.web.example.com/config-checksum": configChecksum},
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{{
						Name:  "nginx", Image: "nginx:alpine",
						Ports: []corev1.ContainerPort{{ContainerPort: 80}},
						VolumeMounts: []corev1.VolumeMount{
							{Name: "html", MountPath: "/usr/share/nginx/html"},
							{Name: "nginx-conf", MountPath: "/etc/nginx/conf.d/default.conf", SubPath: "default.conf"},
						},
					}},
					Volumes: []corev1.Volume{
						{Name: "html", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
							LocalObjectReference: corev1.LocalObjectReference{Name: ds.Name + "-html"},
							Items: []corev1.KeyToPath{{Key: "index.html", Path: "index.html"}},
						}}},
						{Name: "nginx-conf", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
							LocalObjectReference: corev1.LocalObjectReference{Name: ds.Name + "-nginx-config"},
						}}},
					},
				},
			},
		},
	}
	existing := &appsv1.Deployment{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: ds.Namespace, Name: name}, existing); err == nil {
		existing.Spec = newDep.Spec
		return r.Update(ctx, existing)
	}
	return r.Create(ctx, newDep)
}

func (r *DummySiteReconciler) upsertService(ctx context.Context, ds *webv1alpha1.DummySite) error {
	name := ds.Name + "-service"
	newSvc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ds.Namespace, OwnerReferences: ownerRef(ds)},
		Spec: corev1.ServiceSpec{
			Type: corev1.ServiceTypeClusterIP,
			Selector: map[string]string{"app": ds.Name},
			Ports: []corev1.ServicePort{{Port: 80, TargetPort: intstr.FromInt(80)}},
		},
	}
	existing := &corev1.Service{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: ds.Namespace, Name: name}, existing); err == nil {
		existing.Spec = newSvc.Spec
		return r.Update(ctx, existing)
	}
	return r.Create(ctx, newSvc)
}

func (r *DummySiteReconciler) upsertHTTPRoute(ctx context.Context, ds *webv1alpha1.DummySite, routePrefix string) error {
	name := ds.Name + "-httproute"
	ns := gatewayv1.Namespace("envoy-gateway-system")
	matchType := gatewayv1.PathMatchPathPrefix
	port := gatewayv1.PortNumber(80)
	replacePrefix := "/"

	newHR := &gatewayv1.HTTPRoute{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ds.Namespace, OwnerReferences: ownerRef(ds)},
		Spec: gatewayv1.HTTPRouteSpec{
			CommonRouteSpec: gatewayv1.CommonRouteSpec{
				ParentRefs: []gatewayv1.ParentReference{{Name: gatewayv1.ObjectName("eg"), Namespace: &ns}},
			},
			Rules: []gatewayv1.HTTPRouteRule{{
				Matches: []gatewayv1.HTTPRouteMatch{{
					Path: &gatewayv1.HTTPPathMatch{Type: &matchType, Value: &routePrefix},
				}},
				Filters: []gatewayv1.HTTPRouteFilter{{
					Type: gatewayv1.HTTPRouteFilterURLRewrite,
					URLRewrite: &gatewayv1.HTTPURLRewriteFilter{
						Path: &gatewayv1.HTTPPathModifier{
							Type:               "ReplacePrefixMatch",
							ReplacePrefixMatch: &replacePrefix,
						},
					},
				}},
				BackendRefs: []gatewayv1.HTTPBackendRef{{
					BackendRef: gatewayv1.BackendRef{
						BackendObjectReference: gatewayv1.BackendObjectReference{
							Name: gatewayv1.ObjectName(ds.Name + "-service"), Port: &port,
						},
					},
				}},
			}},
		},
	}
	existing := &gatewayv1.HTTPRoute{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: ds.Namespace, Name: name}, existing); err == nil {
		existing.Spec = newHR.Spec
		return r.Update(ctx, existing)
	}
	return r.Create(ctx, newHR)
}

// ---- deletion ----

func (r *DummySiteReconciler) deleteResources(ctx context.Context, namespace, name string) {
	_ = r.Delete(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name + "-html", Namespace: namespace}})
	_ = r.Delete(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name + "-nginx-config", Namespace: namespace}})
	_ = r.Delete(ctx, &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: name + "-deployment", Namespace: namespace}})
	_ = r.Delete(ctx, &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: name + "-service", Namespace: namespace}})
	_ = r.Delete(ctx, &gatewayv1.HTTPRoute{ObjectMeta: metav1.ObjectMeta{Name: name + "-httproute", Namespace: namespace}})
}

// ---- fetch ----

func (r *DummySiteReconciler) fetchHTML(url string) (string, error) {
	c := &http.Client{Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 { return fmt.Errorf("too many redirects") }
			return nil
		},
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil { return "", err }
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; DummySiteController/"+Version+")")
	resp, err := c.Do(req)
	if err != nil { return "", err }
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK { return "", fmt.Errorf("status %d", resp.StatusCode) }
	body, err := io.ReadAll(resp.Body)
	if err != nil { return "", err }
	return string(body), nil
}

// ---- util ----

func ownerRef(ds *webv1alpha1.DummySite) []metav1.OwnerReference {
	return []metav1.OwnerReference{{
		APIVersion: "web.example.com/v1alpha1", Kind: "DummySite",
		Name: ds.Name, UID: ds.UID, Controller: boolPtr(true),
	}}
}

func (r *DummySiteReconciler) hasCondition(conds []webv1alpha1.DummySiteCondition, t, s string) bool {
	for _, c := range conds {
		if string(c.Type) == t && c.Status == s { return true }
	}
	return false
}

func (r *DummySiteReconciler) resourcesExist(conds []webv1alpha1.DummySiteCondition) bool {
	return len(conds) > 0
}

func containsString(s []string, v string) bool { for _, i := range s { if i == v { return true } }; return false }
func removeString(s []string, v string) []string { r := []string{}; for _, i := range s { if i != v { r = append(r, i) } }; return r }
func boolPtr(b bool) *bool          { return &b }
func int32Ptr(i int32) *int32       { return &i }
