# DummySite Kubernetes Controller

A Kubernetes controller that creates a mirrored copy of any website as a served HTML page, exposed via Envoy Gateway.

## Overview

The `DummySite` custom resource allows you to specify a website URL, and the controller will:

1. Fetch the HTML content from the specified URL
2. Create a ConfigMap containing the HTML
3. Deploy an nginx container serving that HTML
4. Expose it via a ClusterIP Service
5. Create an HTTPRoute for Envoy Gateway (prefix `/dummysite`)

## Architecture

```
DummySite (CRD)
    │
    ▼
DummySite Controller
    │
    ├── Creates ConfigMap (stores HTML content)
    ├── Creates Deployment (nginx serving the HTML)
    ├── Creates Service (ClusterIP)
    └── Creates HTTPRoute (Envoy Gateway, prefix /dummysite)
            │
            ▼
        Envoy Gateway (eg, envoy-gateway-system)
```

## Quick Start

### 1. Apply RBAC resources

```bash
kubectl apply -f config/rbac/service_account.yaml
kubectl apply -f config/rbac/role.yaml
kubectl apply -f config/rbac/role_binding.yaml
```

### 2. Build and deploy the controller

```bash
cd dummysite-controller
docker build -t dummysite-controller:5.1 -f Dockerfile .
kubectl apply -f config/manager/manager.yaml
```

Or run locally:

```bash
go run cmd/main.go
```

### 3. Apply the CRD

```bash
kubectl apply -f config/crd/bases/web.example.com_dummysites.yaml
```

### 4. Create a DummySite resource

```yaml
apiVersion: web.example.com/v1alpha1
kind: DummySite
metadata:
  name: example-site
  namespace: default
spec:
  websiteUrl: "https://example.com/"
```

```bash
kubectl apply -f dummysite.yaml
```

### 5. Access the mirrored site

The site is accessible via the Envoy Gateway at `/dummysite` prefix:

```
http://<gateway-address>/dummysite
```

## Resources Created

For each `DummySite` named `example-site`, the controller creates:

| Resource | Name | Purpose |
|----------|------|---------|
| ConfigMap | `example-site-config` | Stores the fetched HTML |
| Deployment | `example-site-deployment` | Runs nginx to serve the HTML |
| Service | `example-site-service` | ClusterIP service for the deployment |
| HTTPRoute | `example-site-httproute` | Routes `/dummysite` prefix to the service via Envoy Gateway |

All resources are owned by the DummySite and will be cleaned up when it is deleted.

## HTTPRoute Configuration

The HTTPRoute is configured to:

- Reference the `eg` Gateway in the `envoy-gateway-system` namespace
- Match requests with the path prefix `/dummysite`
- Route traffic to the ClusterIP Service on port 80

## API Reference

### DummySiteSpec

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `websiteUrl` | string | Yes | The URL of the website to mirror (must start with http:// or https://) |

### DummySiteStatus

| Field | Type | Description |
|-------|------|-------------|
| `websiteUrl` | string | The URL currently served |
| `status` | string | Current status (`Active` or `Error`) |
| `createdAt` | string | Timestamp when resources were created |
| `conditions` | array | Conditions reflecting the resource state |
