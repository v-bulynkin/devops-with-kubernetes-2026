## Monitoring

```
# Add helm repos: Prometheus and Grafana
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo add grafana https://grafana.github.io/helm-charts
# Update local index
helm repo update
# Create separate namespace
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

