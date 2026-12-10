# The project

**Todo-app** serves HTML and JavaScript to the browser. It handles the UI for todo items, including adding, marking as done, and deleting tasks. It also caches random pictures.

**Todo-backend** is the REST API for todo items. It supports `GET`, `POST`, `PUT`, and `DELETE` operations. Todos are saved in a PostgreSQL database. When a todo is created, updated, or deleted, the backend publishes an event to **NATS**.

**Broadcaster** is a notification service. It subscribes to NATS messages and forwards them to an external service (e.g., Telegram or a generic HTTP webhook). It uses NATS queue groups to ensure that each message is processed by exactly one replica, preventing duplicate notifications even when scaled up.

All objects in the project are located in the "project" namespace in Kubernetes.

## CI/CD
GitHub Actions handles the CI part. After commit to `main` branch, Actions build images, push to Docker Hub, commit SHA tags to kustomization.yaml.

ArgoCD handles the CD part. Staging application watches `main` branch, production application watches tags only.

## Architecture

```
[User] <-> [Todo-app] <-> [Todo-backend] <-> [PostgreSQL]
                        |
                        | (publishes events)
                        v
                       [NATS]
                        |
                        | (subscribes via queue group)
                        v
                   [Broadcaster]
                        |
                        | (HTTP POST)
                        v
              [External Service (Telegram/Webhook)]
```

There's two environments:

**Staging**  
Located in the `staging` namespace.  
Staging works on URL prefix "/staging", so the URL is http://example.com/staging  
Each commit to the `main` branch starts deployment.  
Broadcaster just logs all the messages and doesn't send anything outward.  
Database is not backed up.  

**Production**  
Located in the `staging` namespace.  
Production works without URL prefix, so the URL is http://example.com  
Each <u>tagged</u> commit to the `main` branch starts deployment.  
Broadcaster sends notifications to Telegram.  
Database is backed up by `todo-db-backup` CronJob.  


### How it works

1. **User action**: A user creates, completes, or deletes a todo via the frontend.
2. **Backend processing**: `todo-backend` saves changes to PostgreSQL and publishes a JSON event to NATS (`created`, `updated`, or `deleted`).
3. **Event distribution**: NATS delivers the message to exactly one `broadcaster` pod (thanks to queue groups).
4. **Notification**: `broadcaster` forwards the event to the configured external service.
   - For **Telegram**: sends `{"chat_id": "...", "text": "A todo was created: ..."}`
   - For **Generic HTTP**: sends `{"user": "bot", "message": "..."}`
5. **Health & Safety**: Broadcaster only sends notifications if both NATS and the external service are healthy. Occasional message loss is acceptable, but duplicates are strictly prevented.

## Start / stop

In `manifests/configmap.yaml` you must set `BACKEND_BASE_URL` environment variable which points to your base backend URL, for example, `http://example.com:1234`.

After it's completed, start the application:

```
kubectl apply -k .
```

If you use cloud k8s:

- Change `storageClassName` in StatefulSet and PVC manifests to provider's (Timeweb: `storageClassName: nvme.network-drives.csi.timeweb.cloud`)
- Replace Ingress to GatewayClass + Gateway + route in kustomization.yaml.
- Once the external IP of your gateway is known, you will need to change `BACKEND_BASE_URL` in the ConfigMap accordingly and restart the deployments.

Stop and keep persistent data:
```
kubectl delete deploy -n project todo-app-deploy todo-backend-deploy
kubectl delete statefulset -n project todo-pg-stset
```

Stop and delete everything:
```
kubectl delete -k .
```

### 4.2 Liveness and readiness probes

- **Todo-app**: liveness checks `/`, readiness checks backend (`http://todo-backend-svc:5000/todos`) availability.
- **Todo-backend**: liveness checks `/healthz`, readiness checks database availability (`nc -z $DB_HOST $DB_PORT`).
- **Broadcaster**: liveness checks `/healthz`, readiness checks NATS connection status (`/readyz`).

### Github actions

In Github, there are actions that deploys the project to Timeweb cloud k8s (I use Gitea actions). It is triggered after every push to the repository.

You need to set the following environment variables and secrets in Github:

- Environment: IMAGE_TAG (docker images version)
- Secret: KUBE_CONFIG (your kube config)
- Secret: DOCKERHUB_USERNAME (your docker repository username)
- Secret: DOCKERHUB_PASSWORD (your docker repository password)
- Secret: AWS_ACCESS_KEY_ID ("Login" for DB backup to S3 bucket, see below)
- Secret: AWS_SECRET_ACCESS_KEY ("Password" for DB backup to S3 bucket)
- Secret: S3_BUCKET_NAME (S3 Bucket name)
- Secret: S3_URL (S3 URL)
- Secret: BROADCASTER_AUTH_TOKEN (Telegram bot token or API key for external service)
- Secret: BROADCASTER_CHAT_ID (Telegram chat ID for notifications)
- Environment: PROXY_URL (SOCKS5 proxy for Telegram)

If you create a branch in Github, the workflow makes a new namespace with the same name and deploy the app into it. The main branch is still be deployed in the namespace "project".  
If the branch has been deleted, another workflow removes its relative namespace (except "project").

### 4.8 ArgoCD

The plan is

1. Install k8s cluster (without ingress controller)
2. Install Envoy: `helm upgrade --install eg oci://docker.io/envoyproxy/gateway-helm --version v1.10.0 -n envoy-gateway-system --create-namespace`
3. Apply manifests from the **envoy** directory to create GatewayClass and Gateway:
```
kubectl apply -f envoy/gatewayclass.yaml -f envoy/gateway.yaml
```
4. Install ArgoCD
```
kubectl create namespace argocd
kubectl apply -n argocd --server-side --force-conflicts -f https://raw.githubusercontent.com/argoproj/argo-cd/stable/manifests/install.yaml
```

5. Edit ConfigMap `argocd-cmd-params-cm`, adding
```
data:
  server.basehref: /argocd
  server.insecure: 'true' # HTTPS off
  server.rootpath: /argocd
  server.session.cookie.path: /argocd
```
Then, restart argocd-server: `kubectl rollout restart deployment argocd-server -n argocd`.

The ArgoCD will be available at `http://<yourClusterAddress>/argocd`

6. Create secrets for your environments (they are managed outside od ArgoCD):
```bash
# "todo-secret" with DB password (for staging and production)
kubectl create namespace staging
kubectl create secret generic todo-secret -n staging \
  --from-literal=DB_PASSWORD="postgres staging password" \
  --dry-run=client -o yaml | kubectl apply -f -
kubectl create secret generic todo-secret -n production \
  --from-literal=DB_PASSWORD="postgres production password" \
  --dry-run=client -o yaml | kubectl apply -f -

# "broadcaster-secret" for sending Telegram notifications (production only)
kubectl create namespace production
kubectl create secret generic broadcaster-secret -n production \
  --from-literal=BROADCASTER_AUTH_TOKEN="your Telegram token" \
  --from-literal=BROADCASTER_CHAT_ID="your chat ID" \
  --dry-run=client -o yaml | kubectl apply -f -

# Restart broadcaster if it's currently running
kubectl rollout restart deployment broadcaster -n production
```

7. Config ConfigMaps for environments (project/overlays) - BACKEND_BASE_URL, PROXY_URL (Telegram proxy), ROUTE_SUFFIX (URL suffix for a specific environment), etc.

8. Apply ArgoCD application manifests
```bash
# both staging and production (root manifest applies everything in project/argocd/apps subfolder)
kubectl apply -f project/argocd/root.yaml
```

## Monitoring

In Grafana you can make a query to Loki
```
{namespace="project"} |= "ERROR"
```

and it will show errors from backend if the todo string exceeds the limit (default 140 characters):
```
2026-11-07 11:44:24,271 - ERROR - Failed to add todo: Task exceeds 140 characters. Length: 160
2026-11-07 11:40:57,292 - ERROR - Failed to add todo: Task exceeds 140 characters. Length: 285
2026-11-07 11:40:02,044 - ERROR - Failed to add todo: Task exceeds 140 characters. Length: 142
```

## DB backup to S3 bucket

There's a [CronJob](manifests/cronjob-db-backup.yaml) which makes daily (1:00 AM) backups to S3 bucket. The credentials secret "timeweb-s3" for work with S3 bucket generates during Github action after push. All real credentials are saved in Github Actions secrets.

## Resources limits and autoscaling

There are resources limits for todo-app, todo-backend, and broadcaster pods. When these thresholds are exceeded, another pod is deployed. Maximum quantity of each pod replicas is 5. If the load has dropped below the 50% of the limit, extra pods will be removed in 5 minutes.

## Misc

Cronjob to add/remove "Read <random Wikipedia link>" to the todo list every hour:
```
kubectl apply -n project -f manifests/cronjob.yaml
kubectl delete -n project -f manifests/cronjob.yaml
```

## Screenshots

Todo-app (URL: your BACKEND_BASE_URL/)

![Todo-app](pics/todo-app-4.5.png)

Todo-backend (URL: your BACKEND_BASE_URL/todos)

![Todo-backend](pics/todo-backend-4.5.png)

### 3.12 monitoring task

There are no included monitoring system for apps/pods/containers in TimeWeb managed k8s, but there is a possibility to quickly start Loki/Grafana and see the logs. I applied the manifests through Headlamp. Here's the screenshot of backend logs while adding todos to backend.

![grafana](pics/grafana-3.12.png)

## General description of the project

The project is a simple todo application with the familiar features of create, read, update, and delete (CRUD). Todo is a text like "I need to clean the house" that can be in the state of not-done or done.

However, the project app is not just a normal todo app, it has some additional features, many of which shall be added to it as separate microservices. The following picture shows some of the services that were added to the project app along the way.

![Project scheme](pics/project-scheme.png)

## Comparison: DBaaS vs. Self-managed PostgreSQL

#### 1. Setup and initial configuration

- DBaaS: Deployment is very simple: "click-and-run" or a single Terraform module.
- Self-managed: Requires significant engineering to build a production-ready stack: creating custom images, configuring StatefulSets, StorageClasses for PV, etc.

#### 2. Maintenance and operations

- DBaaS: The cloud provider handles security patches, version upgrades, and automatic failover (high availability). Scaling is a simple configuration change.
- Self-managed: You are responsible for the entire lifecycle. You must manage version upgrades, kernel patches, and implement your own High Availability logic to avoid downtime during node failures.

#### 3. Backup & Disaster Recovery (DR)

- DBaaS: Built-in, automated backups and seamless recovery. Restoring a database is a standard, tested procedure.
- Self-managed: You must implement and test your own strategy. This typically involves using third-party tools (like Velero) or complex Operators. Ensuring "crash-consistency" during backups in a containerized environment requires expert handling.

#### Summary

Choose DBaaS if you want speed, reliability, and lower operational overhead. It is ideal for most applications where engineering time is more expensive than cloud prices.  
Choose Self-managed if you need extreme customization (e.g., specific OS kernel tweaks) or if you have a large-scale, highly optimized platform where the savings on direct infrastructure costs outweigh the increased cost of a dedicated DevOps/DBA team.

