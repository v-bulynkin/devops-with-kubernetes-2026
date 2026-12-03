## Monitoring

```
# Add helm repos: Prometheus and Grafana
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo add grafana https://grafana.github.io/helm-charts
# Update local index
helm repo update
# Create separate namespace (this is a duplication, just in case, since the command to create the namespace is already included further down in the `helm upgrade` arguments)
kubectl create namespace monitoring
```

Then, look at `root_url` in grafana-values.yaml and change this section as you need.

After that, install all the components with configs:

```
helm upgrade --install prom prometheus-community/prometheus \
  --namespace monitoring \
  --create-namespace \
  --values prom-values.yaml
 
helm upgrade --install loki grafana/loki \
  --namespace monitoring \
  --values loki-values.yaml
 
helm upgrade --install k8smon grafana/k8s-monitoring \
  --namespace monitoring \
  --values k8smon-values.yaml
 
helm upgrade --install grafana grafana/grafana \
  --namespace monitoring \
  --values grafana-values.yaml
```

Then, add external access to Prometheus and Grafana by creation Gateway and HTTPRoute:

```
kubectl apply -f gatewayclass.yaml -f gateway.yaml -f route.yaml
```

By default, Grafana will be accessible at http://k1:8081/grafana and Prometheus at http://k1:8081/

### 4.3 screenshot

A query that shows the number of pods created by StatefulSets in "prometheus namespace" (Prometheus is in the monitoring namespace).

![A query that shows the number of pods created by StatefulSets in monitoring namespace](pics/prometheus-4.3.png)

