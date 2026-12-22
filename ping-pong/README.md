# Ping-pong app

Application that simply responds with "pong $NUMBER" to a GET request and increases a counter (the $NUMBER) so that you can see how many requests have been sent. The counter is kept in Postgres DB. Route requests directed '/' to it.

Ping-pong app responds itself to the URL /, but externally available at /pingpong due to HTTPRoute.

Works together with [log-output app](../log-output/README.md), showing current score on its webpage (via HTTP GET requests to URL /pings from log-output-reader container).

## Build image
```
# in the Dockerfile directory
docker build -t bvadocker/ping-pong:3.4 .
# push
docker push bvadocker/ping-pong:3.4
```
Dockerhub page: https://hub.docker.com/r/bvadocker/ping-pong

## Start / stop
Start / update
```
kubectl apply -k ../log-output
kubectl apply -k .
```

Stop and keep persistent data:
```
kubectl delete deploy -n exercises ping-pong log-output
kubectl delete statefulset -n exercises ping-pong-pg-stset
```

Stop and delete everything:
```
kubectl delete -k .
kubectl delete -k ../log-output
```

## External access to the webpage

### In a local k3d
If you use k3d, you should forward a port to your cluster from Docker, for example, `-p 8081:80@loadbalancer`.  
In this case, the external access will be http://\<your docker server ip or localhost\>:8081  
Ingress path: /pingpong  
Service port: 5000  
Pod port: 5000

URL example: http://k1:8081/pingpong

### In a cloud

This chapter describes the specifics of installing the application on Timeweb cloud.

In StatefulSet:

- storageClassName: nvme.network-drives.csi.timeweb.cloud
- storage: 1Gi (it's minimum)

#### Service if using loadbalancer

- set `type: LoadBalancer` in spec
- ports:  
```
ports:
    - port: 80
      targetPort: 5000
      appProtocol: k8s.timeweb.cloud/proto-tcp
```
- add annotations (optional):  
```
annotations:
    k8s.timeweb.cloud/attached-loadbalancer-preset-id: "5117"
    k8s.timeweb.cloud/attached-loadbalancer-no-external-ip: "false"
    k8s.timeweb.cloud/attached-loadbalancer-ddos-guard-external-ip: "false"
```

Don't apply ingress manifest!

#### Service if using Ingress

- set `type: ClusterIP` in spec
- ports (remove appProtocol key):  
```
ports:
    - port: 80
      targetPort: 5000
```
- remove annotations

Apply the Ingress (see in log-output) after all other manifests.

#### Route if using Gateway API

Gateway API add gatewayclass and gateway in log-output app and routes in both apps. Ingress is no longer used in this case.

## 4.1 Readiness probe

The ping-pong app has a readiness probe which checks database availability and be ready only if DB port responses.

## 4.4 AnalysisTemplate

Here's [an analysis template](manifests/analysistemplate.yaml) which measures the CPU consuming in the last 5 minutes in the ping-pong's namespace ("exercises"). It's used for update control. If the CPU usage rate sum for the namespace increases above a set value (default 0.5 of 1 CPU core) within 5 minutes, revert the update.

This template uses Prometheus to retrieve the metrics, so install it beforehand.

Edit the template if you have another Prometheus address in your cluster, you need FQDN and port of its service.

[More about AnalysisTemplate and AnalysisRun](https://argoproj.github.io/argo-rollouts/architecture/#analysistemplate-and-analysisrun)

For using AnalysisTemplate, you must install argo-rollouts to your cluster:

```
kubectl create namespace argo-rollouts
kubectl apply --server-side -n argo-rollouts -f https://github.com/argoproj/argo-rollouts/releases/latest/download/install.yaml
```

To apply the AnalysisTemplate manifest, run

```
kubectl apply -f manifests/analysistemplate.yaml
```

## 5.7 Deploy to serverless

Request chain:

```
browser -> http://k1:8081  (Docker forwards 8081 -> cluster port 80)
  -> Gateway eg, listener http:80
  -> HTTPRoute ping-pong-route (catch-all, matches any Host):
       /pings    -> URLRewrite hostname -> ping-pong-svc.exercises.svc.cluster.local
       /pingpong -> URLRewrite hostname + ReplacePrefixMatch /
  -> Service eg-loopback (stable name, selector on the Envoy pods)
  -> Envoy pod port 10080 = listener 80 (Envoy shifts privileged ports
     +10000 because the proxy container runs as non-root)
  -> Knative revision route (injects the Knative-Serving-Revision header)
  -> activator: if there are 0 replicas it wakes the revision
     (wake-from-zero), otherwise proxies to a live pod
```

Key decisions:

1. **Stable FQDNs instead of revision names.** The `backendRefs` and the
   hostname rewrites use `ping-pong-svc.exercises.svc.cluster.local` - the
   stable name owned by the Knative Route itself. The revision name
   (`ping-pong-svc-0000N`) changes when the service is recreated, and the
   manifests do not depend on it: the Host -> revision mapping inside Envoy
   is handled by the Knative-managed route.

2. **Why `eg-loopback` exists.** Envoy Gateway rejects `ExternalName` services
   as backendRefs, and referencing the data-plane service directly
   (`envoy-envoy-gateway-system-eg-<hash>`) is impossible - its name is
   hashed. `eg-loopback` is a plain ClusterIP service with a stable name and
   a selector on the Envoy pods; requests bounce back through the same Envoy
   via it, where the Knative revision route already matches the Host.

3. **Why the Gateway `eg` needs a 5000 listener**
   (`gateway/manifests/gateway.yaml`). The prebuilt log-output reader image
   hardcodes `http://ping-pong-svc:5000`. The service
   `ping-pong-svc` (ExternalName, owned by Knative) points at the Envoy
   data-plane service; that service's ports mirror the Gateway listeners.
   Without a 5000 listener on the Gateway the reader got connection timeouts
   - that was the "Name has no usable address" / timeout error. Listener 5000
   is non-privileged, so Envoy does not shift it (the +10000 shift applies
   only to ports < 1024 in the non-root container).

4. **The `ping-pong-local` route** (hostname `ping-pong-svc`) accepts the
   reader's requests with Host `ping-pong-svc:5000` (Envoy strips the port
   when matching hostnames) and rewrites the Host to
   `ping-pong-svc.exercises.svc.cluster.local` so the Knative route can
   recognize the revision.

5. **App port.** The image `bvadocker/ping-pong:3.4` hardcodes port 5000,
   while Knative requires the container to listen on `$PORT` (8080).
   `manifests/knative-service.yaml` overrides the container command so Flask
   runs on `$PORT` - no image rebuild needed. `app.py` in this repo already
   honors `$PORT`.

6. **No `hostnames` in the user routes (catch-all on purpose).** Envoy picks
   a virtual host by the Host header, and an exact vhost always beats a
   catch-all one. `ping-pong-route` and `log-output-route` carry no
   `hostnames`, so they match ANY external host name (k1, k2, ...) without
   manifest changes. Determinism is preserved by Envoy's matching rules:
   the loopback re-entry traffic (Host
   `ping-pong-svc.exercises.svc.cluster.local`) hits the exact vhost of the
   Knative-managed route, which wins over the catch-all, and inside the
   catch-all vhost the specific paths `/pings` and `/pingpong` beat
   log-output's `/` rule. Note: removing `hostnames` from only ONE of the
   two routes breaks routing - the remaining exact vhost is more specific
   and hijacks the requests. `ping-pong-local` keeps
   `hostnames: [ping-pong-svc]` because that name is a stable contract
   with the prebuilt reader image.

7. **Route timeouts are disabled (`"0s"`) on every hop.** Envoy's default
   15 s route timeout applied to the Knative-managed route hop and turned
   slow wake-from-zero cold starts into a single 504 on the first request
   after idle. Timeouts are per-rule; both the user routes
   (`manifests/route.yaml`) and the Knative-managed route (via Knative's
   `HTTPRouteRequestTimeout` supported-feature in `config-gateway`) now
   carry `timeouts.request: "0s"` = no timeout.

