# devops-with-k8s-2026

## Chapter 2

[1.1](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/1.1/log-output) - log-output app  
[1.2](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/1.2/project/todo-app) - todo-app  
[1.3](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/1.3/log-output) - log-output deploy manifest  
[1.4](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/1.4/project/todo-app) - todo-app deploy manifest  
[1.5](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/1.5/project/todo-app#check-if-it-works-in-k8s) - port-forward  
[1.6](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/1.6/project/todo-app#service-external-access-to-the-webpage) - Service (NodePort)  
[1.7](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/1.7/log-output) - log-output (webpage, Ingress)  
[1.8](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/1.8/project/todo-app#external-access-to-the-webpage) - todo-app (Ingress)  
[1.9](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/1.9/ping-pong) - ping-pong app (shared Ingress with log-output)  
[1.10](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/1.10/log-output) - split log-output to 2 containers (shared emptyDir in a pod)  
[1.11](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/1.11/log-output) - PV, PVC (log-output and ping-pong share one volume)  
[1.12](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/1.12/project/todo-app) - PV, PVC, downloading and caching random pic for 10 min (todo-app)  
[1.13](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/1.13/project/todo-app) - todo-app: add input field, send button and hardcoded todos  

## Chapter 3

[2.1](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/2.1/log-output) - log-output get counter from ping-pong via HTTP GET  
[2.2](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/2.2/project) - add todo-backend and add todos feature (keeping in memory for now)  
[2.3](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/2.3/ping-pong) - add "exercises" namespace and move log-output and ping-pong into it  
[2.4](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/2.4/project) - add "project" namespace and move project into it  
[2.5](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/2.5/log-output) - add ConfigMap to log-output  
[2.6](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/2.6/project) - add ConfigMap to project (no hardcoded ports, URLs or other configurations in the source code)  
[2.7](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/2.7/ping-pong) - ping-pong counter in Postgres DB (+ kustomization, initContainer)  
[2.8](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/2.8/project) - project todos in Postgres DB (+ kustomization, initContainer)  
[2.9](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/2.9/project) - add todo (random Wikipedia URL) every hour by cronjob  
[2.10](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/2.10/project) - show errors from backend if the todo string exceeds the limit  

## Chapter 4 (cloud)

<sup>Due to GKE unavailability for me, using Timeweb cloud</sup>

[3.1](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/3.1/ping-pong) - publish ping-pong app in the cloud with LoadBalancer service  
[3.2](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/3.2/log-output) - Deploy the "Log output" and "Ping-pong" applications into the cloud and expose it with Ingress  
[3.3](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/3.3/log-output) - Replace the Ingress with Gateway API in the "Log output" and "Ping-pong" applications  
[3.4](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/3.4/ping-pong) - Ping-pong app now responds itself to the URL /, but externally available at /pingpong due to HTTPRoute  
[3.5](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/3.5/project) - Deploy project to the cloud and use Kustomize  
[3.6](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/3.6/project) - Build and deploy to the cloud using Github Actions  
[3.7](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/3.7/project) - Each branch is deployed to a separate namespace with the same name  
[3.8](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/3.8/project) - Each namespace is deleted after branch with the same name (except project)  
[3.9](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/3.9/project#comparison-dbaas-vs-self-managed-postgresql) - Comparison: DBaaS vs. Self-managed PostgreSQL  
[3.10](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/3.10/project) - Add backup DB to S3 CronJob  
[3.11](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/3.11/project#resources-limits-and-autoscaling) - Add resources limits to deploys and HorizontalPodAutoscalers  
[3.12](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/3.12/project#312-monitoring-task) - Monitoring: view the application logs for the project in the cloud  

## GitOps and friends 

[4.1](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/4.1/log-output#41-readiness-probe) - Readiness probe for Log output and Ping-pong applications  
[4.2](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/4.2/project) - Add probes to the project  
[4.3](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/4.3/monitoring) - Write a query that shows the number of pods created by StatefulSets in prometheus namespace  
[4.4](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/4.4/ping-pong#44-analysistemplate) - AnalysisTemplate for the Ping-pong app that will follow the CPU usage of all containers in the namespace  
[4.5](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/4.5/project#screenshots) - "Done" field for todos that are already done  
[4.6](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/4.6/project) - Add Broadcaster service which subscribes to NATS events and sends messages to Telegram or generic HTTP endpoint  
[4.7](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/4.7/log-output#47-gitops) - GitOps for Log output application  
[4.8](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/4.8/project#48-argocd) - GitOps for the project (main branch only)  
[4.9](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/4.9/project) - GitOps for the project (staging: deploy from main branch, no DB backup, no external notifications; production: deploy from tags)  
[4.10](https://github.com/v-bulynkin/todo-app-code/tree/4.10) - Different repositories for [the code](https://github.com/v-bulynkin/todo-app-code) and [configurations](https://github.com/v-bulynkin/todo-app-config)  

## Under the hood

[5.1](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/5.1/dummysite-controller) - DIY CRD & Controller (*dummysite* creates an HTML page from any URL)  

[5.6](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/5.6/serverless) - Trying serverless  
[5.7](https://github.com/v-bulynkin/devops-with-kubernetes-2026/tree/5.7/log-output#57-deploy-to-serverless) - Deploy ping-pong app as serverless  
