# DummySite Kubernetes Controller

A Kubernetes controller that mirrors any website and serves it inside the cluster via Envoy Gateway.

## Architecture

```
DummySite (CRD)
    │
    ▼
DummySite Controller
    │
    ├── ConfigMap <name>-html          (fetched HTML)
    ├── Deployment <name>-deployment   (nginx:alpine)
    ├── Service  <name>-service        (ClusterIP)
    └── HTTPRoute <name>-httproute     (→ Gateway eg, prefix /dummysite, URLRewrite)
```

The HTTPRoute matches on `PathPrefix <routePrefix>` and carries a `URLRewrite` filter (`ReplacePrefixMatch` → `/`). As a safety net, the nginx pod also gets a custom server config (`<name>-nginx-config`) that rewrites anything under the prefix to the single `index.html`. The site works whether or not the gateway applies the rewrite filter.

## Image Tags (read this before debugging a 404)

The controller Deployment uses `imagePullPolicy: Always` and a versioned tag
(`bvadocker/dummysite-controller:v5`). **Bump the tag on every build** (v5 → v6 → …)
or keep the same tag only if you rely on `imagePullPolicy: Always` to re-pull it.

Why this matters: with a fixed tag like `:latest` and `imagePullPolicy: IfNotPresent`,
kubelet never re-pulls an image that is already cached on the node, so an **old
controller binary silently keeps running** after you push a new image. That is the
classic cause of "I deployed the fix but still get the old behaviour".

Verify which version is actually running:

```bash
kubectl logs deploy/dummysite-controller | head -1
# expect: dummysite-controller starting  ... "version" "v5"
```

## Quick Start

### 1. Deploy RBAC

```bash
kubectl apply -f config/rbac/service_account.yaml
kubectl apply -f config/rbac/role.yaml
kubectl apply -f config/rbac/role_binding.yaml
```

### 2. Deploy the controller

```bash
kubectl apply -f config/manager/manager.yaml
```

### 3. Apply the CRD

```bash
kubectl apply -f config/crd/bases/web.example.com_dummysites.yaml
```

### 4. Create a DummySite

```bash
kubectl apply -f examples/dummysite-example.yaml
```

### 5. Verify

```bash
kubectl get dummysite example-site -o yaml
kubectl get httproute example-site-httproute -o yaml
```

Visit `http://<gateway-address>/dummysite` to see the mirrored site.

## API Reference

### DummySiteSpec

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `websiteUrl` | string | Yes | URL of the website to mirror (http:// or https://) |
| `routePrefix` | string | No | URL prefix (default: `/dummysite`). Can be `/mummysite`, `/zummysite`, etc. |

Changing `routePrefix` triggers the controller to update the HTTPRoute.

### Example with custom prefix

```yaml
apiVersion: web.example.com/v1alpha1
kind: DummySite
metadata:
  name: my-site
spec:
  websiteUrl: "https://example.com/"
  routePrefix: "/mummysite"
```

The site will be accessible at `http://<gateway-address>/mummysite`.

## Uninstalling

To remove the controller and all its resources, follow the order below:

```bash
# 1. Delete all DummySite instances first
kubectl delete dummysite --all

# 2. Delete the controller
kubectl delete -f config/manager/manager.yaml

# 3. Delete the CRD (this removes the kind from the API server)
kubectl delete -f config/crd/bases/web.example.com_dummysites.yaml

# 4. Delete RBAC
kubectl delete -f config/rbac/role_binding.yaml
kubectl delete -f config/rbac/role.yaml
kubectl delete -f config/rbac/service_account.yaml
```

> **Note:** Always delete DummySite instances before deleting the CRD. Otherwise orphaned ConfigMaps, Deployments, Services, and HTTPRoutes will remain in the cluster (OwnerReferences are removed when the CRD is deleted).

## Troubleshooting: 404 under the prefix

1. **Old controller binary.** Check the startup log line above. If the version is
   wrong, the node is running a cached image — bump the tag in
   `config/manager/manager.yaml` (and `Makefile` `IMG`), rebuild, push, and
   `kubectl apply -f config/manager/manager.yaml`.
2. **Stale DummySite children.** If you changed the prefix or the controller
   version, delete the instance so everything is recreated cleanly:
   `kubectl delete dummysite <name>` then `kubectl apply -f examples/dummysite-example.yaml`.
3. **Check what nginx actually has.**
   `kubectl get configmap <name>-nginx-config -o jsonpath='{.data.default\.conf}'`
   should contain `location <prefix> { rewrite ... }`.
4. **Check the route reached the backend.** A 404 body served by `nginx/...`
   means Envoy Gateway routing works and the request reached the pod — the fix
   is then in the controller image, not in Envoy.

## Makefile targets

| Target | Description |
|--------|-------------|
| `make deploy` | Deploy RBAC, CRD, and controller |
| `make deploy-example` | Deploy the example DummySite |
| `make undeploy` | Remove controller, CRD, and RBAC (delete DummySites first!) |
| `make run` | Run controller locally against current kubeconfig |
