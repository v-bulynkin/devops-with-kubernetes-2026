# Serverless

## Install k3d cluster

Without Traefik and with adding server address to TLS certificate (for example, 192.168.1.21) for remote management.

```bash
k3d cluster create --port 8082:30080@agent:0 -p 8081:80@loadbalancer --agents 2 \
--k3s-arg "--tls-san=192.168.1.21@server:0" --k3s-arg "--disable=traefik@server:0"
```

## Install Knative
https://knative.dev/docs/install/yaml-install/serving/install-serving-with-yaml/
```bash
# Install Knative CLI tools (https://github.com/knative/client/releases)
wget https://github.com/knative/client/releases/download/knative-v1.24.1/kn-linux-amd64
mv kn-linux-amd64 kn
sudo chmod +x kn
sudo mv kn /usr/local/bin
# check version
kn version

# Install CRDs
kubectl apply -f https://github.com/knative/serving/releases/download/knative-v1.24.2/serving-crds.yaml
# Install core
kubectl apply -f https://github.com/knative/serving/releases/download/knative-v1.24.2/serving-core.yaml
# Install Kourier as a networking layer
kubectl apply -f https://github.com/knative-extensions/net-kourier/releases/download/knative-v1.24.2/kourier.yaml
# Configure Knative to use Kourier by default
kubectl patch configmap/config-network \
--namespace knative-serving \
--type merge \
--patch '{"data":{"ingress-class":"kourier.ingress.networking.knative.dev"}}'
# Get the external IP address (FQDN) to later configure DNS
kubectl --namespace kourier-system get service kourier
# Configure DNS (Magic DNS)
kubectl apply -f https://github.com/knative/serving/releases/download/knative-v1.24.2/serving-default-domain.yaml

# Verify the installation (all pods must have Running or Completed status:
kubectl get pods -n knative-serving
```
## Deploy Hello World service
https://knative.dev/docs/getting-started/first-service/
```bash
kn service create hello \
--image ghcr.io/knative/helloworld-go:latest \
--port 8080 \
--env TARGET=World
```
## Autoscaling
https://knative.dev/docs/getting-started/first-autoscale/
```bash
# Show URL
echo "Accessing URL $(kn service describe hello -o url)"
Accessing URL http://hello.default.172.19.0.2.sslip.io
# Get message
curl "$(kn service describe hello -o url)"
Hello World!
# Watch how pods scale to 0 replicas (in a couple of minutes)
kubectl get pod -l serving.knative.dev/service=hello -w
NAME                                      READY   STATUS    RESTARTS   AGE
hello-00001-deployment-7bcc748996-d9lrf   2/2     Running   0          4s
hello-00001-deployment-7bcc748996-d9lrf   2/2     Terminating   0          62s
hello-00001-deployment-7bcc748996-d9lrf   2/2     Terminating   0          62s
hello-00001-deployment-7bcc748996-d9lrf   1/2     Terminating   0          92s
hello-00001-deployment-7bcc748996-d9lrf   0/2     Error         0          92s
hello-00001-deployment-7bcc748996-d9lrf   0/2     Error         0          93s
hello-00001-deployment-7bcc748996-d9lrf   0/2     Error         0          93s
```
## Traffic splitting
https://knative.dev/docs/getting-started/first-traffic-split/
```bash
# Deploy the updated version of your Knative Service
kn service update hello --env TARGET=Knative
Service 'hello' updated to latest revision 'hello-00002' is available at URL:
http://hello.default.172.19.0.2.sslip.io

# By default, all the traffic goes to the new revision
kn revisions list
NAME          SERVICE   TRAFFIC   TAGS   GENERATION   AGE   CONDITIONS   READY   REASON
hello-00002   hello     100%             2            82s   3 OK / 4     True
hello-00001   hello                      1            22m   3 OK / 4     True

# Set traffic 50/50 between the revisions
kn service update hello \
--traffic hello-00001=50 \
--traffic @latest=50
# Check status
kn revisions list
NAME          SERVICE   TRAFFIC   TAGS   GENERATION   AGE     CONDITIONS   READY   REASON
hello-00002   hello     50%              2            2m52s   3 OK / 4     True
hello-00001   hello     50%              1            23m     3 OK / 4     True

# Check real balancing
curl "$(kn service describe hello -o url)"
Hello Knative!
curl "$(kn service describe hello -o url)"
Hello World!
```

## Etc
```bash
# How to access from outside
curl -H "Host: hello.default.172.19.0.2.sslip.io" http://k1:8081

# Show your URL
kubectl get ksvc  
NAME    URL                                        LATESTCREATED   LATESTREADY   READY   REASON
hello   http://hello.default.172.19.0.2.sslip.io   hello-00002     hello-00002   True
```
## Cleanup
```bash
kn service delete hello
```