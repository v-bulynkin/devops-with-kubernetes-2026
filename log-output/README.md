# Log output app

Shows the following information on the web page (example):
```
file content: this text is from file

env variable: MESSAGE=hello world

2026-10-31T13:30:54.334Z: 2a6d9f64-1eb6-4a9f-b1b5-2924f14e138a

Ping / Pongs: 2
```

The Log output app is divided into two containers which work in one pod:

1. Writer - generates the string starts from current time and writes it every 5 seconds to file `/shared/data.txt` and to stdout;
1. Reader - accumulates information and shows it on the webpage.

The `/shared` directory is an persistent volume (PV) in a pod so both containers can work with it.

"File content" and "env variable" are taken from the [ConfigMap](manifests/configmap.yaml).  
A value in the "Ping / Pongs" sting is obtained from [ping-pong app](../ping-pong/).

## Build image
```
# in the Dockerfile directory
docker build -t bvadocker/log-output-writer:2.1 -f Dockerfile.writer .
docker build -t bvadocker/log-output-reader:2.5 -f Dockerfile.reader .
# push
docker push bvadocker/log-output-writer:2.1
docker push bvadocker/log-output-reader:2.5
```
Dockerhub pages:  
https://hub.docker.com/r/bvadocker/log-output-writer  
https://hub.docker.com/r/bvadocker/log-output-reader

## Start / stop
Start / update
```
kubectl apply -k .
kubectl apply -k ../ping-pong
```

Stop and keep persistent data:
```
kubectl delete deploy -n exercises ping-pong log-output
kubectl delete statefulset -n exercises ping-pong-pg-stset
```

Stop and delete everything:
```
kubectl delete -k ../ping-pong
kubectl delete -k .
```

## External access to the webpage

### In a local k3d
If you use k3d, you should forward a port to your cluster from Docker, for example, `-p 8081:80@loadbalancer`.  
In this case, the external access will be http://\<your docker server ip or localhost\>:8081  
Ingress path: /  
Service port: 5000  
Pod port: 5000

URL example: http://k1:8081

### In a cloud
Here is an example for Timeweb cloud provider.

You have to install the following addons before starting apps:

- [CSI driver](https://timeweb.cloud/docs/k8s/addons#csi-driver) is necessary to create PVC.
- [Nginx Ingress](https://timeweb.cloud/docs/k8s/addons#nginx-ingress) (if Ingress is used for accessing apps) or [Envoy Gateway](https://timeweb.cloud/docs/k8s/addons#envoy-gateway) (if Gateway API is used for accessing apps).

#### If using Ingress (Nginx Ingress addon)

Install Nginx Ingress controller to your cluster before starting apps. It allows to obtain an external IP address.

After deploy, check your external IP:

```
kubectl get ingress -n exercises
NAME                 CLASS   HOSTS   ADDRESS          PORTS   AGE
log-output-ingress   nginx   *       201.34.148.107   80      22m
```

If you see an IP address in the ADDRESS column, try to access the app in a browser using this IP.

If there is no address, check if Ingress controller pod is running:
```
kubectl get pods -A | grep -iE "ingress|nginx"
```

If so, try to recreate the ingress:
```
kubectl delete ingress log-output-ingress -n exercises
kubectl apply -f .\manifests\ingress.yaml
```

Give the ingress a couple of minutes after recreation to obtain an external IP.

#### If using Gateway API (Envoy Gateway addon)

In this case, install the Envoy Gateway controller addon to your cluster before starting apps and remove the Nginx Ingress controller addon from your cluster if it was installed (to save resources).

Ingress manifest is no longer used in this case.

Remove ingress and create gatewayclass (provider-specific and without namespace like PV objects), gateway and route.

Functionality check:
```
kubectl get gatewayclass envoy-gateway            # ACCEPTED=True
kubectl get gateway exercises-gateway -n exercises # PROGRAMMED=True, ADDRESS has to show the external IP for web access
```

## 4.1 Readiness probe

The log output app has a readiness probe which checks ping-pong service /pings availability (http://ping-pong-svc:5000/pings) and log-output app be ready only if ping-pong service responses.

## 4.7 GitOps

There's a [Github workflow](../.github/workflows/log-output.yaml) which builds new images after each push, writes new tags to `kustomization.yaml` and pushes to repository back. Afterwards, the ArgoCD syncronizes the changes to the cluster.

## 5.7 Deploy to serverless

In this case, ping-pong app is serverless. It scales to 0 if not used and wake up again after request. To achieve this, you need **Envoy gateway** and **Knative** with **net-gateway-api controller**.
```bash
# Install Envoy Gateway
helm upgrade --install eg oci://docker.io/envoyproxy/gateway-helm --version v1.10.1 -n envoy-gateway-system --create-namespace
```

Create gateway and configure it.

- `gatewayclass.yaml` - GatewayClass `envoy`. The Envoy Gateway install provides
  the controller, not this object, so it lives in the repo.
- `gateway.yaml` - Gateway `eg` with listeners 80 (external entry, reached via
  Docker port 8081) and 5000 (needed because the prebuilt log-output reader
  image hardcodes `http://ping-pong-svc:5000`).
- `loopback.yaml` - the `eg-loopback` ClusterIP Service + ReferenceGrant (see
  the comments in that file for why the loopback exists).

```bash
# Create the GatewayClass, Gateway and loopback Service
kubectl apply -f envoy/gatewayclass.yaml -f envoy/gateway.yaml -f envoy/loopback.yaml
```

Install Knative with net-gateway-api.

```bash
# Install Knative
kubectl apply -f https://github.com/knative/serving/releases/latest/download/serving-crds.yaml
kubectl apply -f https://github.com/knative/serving/releases/latest/download/serving-core.yaml
# Install net-gateway-api
kubectl apply -f https://github.com/knative-extensions/net-gateway-api/releases/latest/download/net-gateway-api.yaml

```

The script `envoy/patch-config-gateway.sh` derives the Envoy data-plane Service name (its suffix is a
per-cluster hash, so it cannot be hardcoded), patches both
`external-gateways` and `local-gateways` in `config-gateway`, and restarts
the controller only if something actually changed. It is idempotent so safe to re-run at any time.

`supported-features: [HTTPRouteRequestTimeout]` makes Knative render
`timeouts.request: "0s"` on the HTTPRoutes it manages - no Envoy route timeout
anywhere, so a wake-from-zero cold start returns 200 instead of a 504.

```bash
# Point Knative at the Envoy Gateway
bash envoy/patch-config-gateway.sh
```

Deploy the applications.
```bash
kubectl apply -k log-output
kubectl apply -k ping-pong
```

_**Note:** readiness probe removed from the log-output deployment manifest. Polling `http://ping-pong-svc:5000/pings` prevents ping-pong app scaling-to-zero._

Look at [ping-pong readme](../ping-pong/README.md#57-deploy-to-serverless) for details about architecture.