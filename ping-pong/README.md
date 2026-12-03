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
