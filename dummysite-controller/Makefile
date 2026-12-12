# DummySite Controller Makefile

# Image configuration.
# IMPORTANT: bump the tag (v5 -> v6 -> ...) on every build and keep
# imagePullPolicy: Always in config/manager/manager.yaml. With a fixed tag
# like :latest and imagePullPolicy IfNotPresent, kubelet never re-pulls the
# image and an old binary silently keeps running in the cluster.
IMG ?= bvadocker/dummysite-controller:v5
DOCKER ?= docker

# Go paths
GO ?= $(shell which go)
GOFLAGS ?=

.PHONY: all
all: build

.PHONY: build
build: ## Build the manager binary
	$(GO) build $(GOFLAGS) -o bin/manager ./cmd/main.go

.PHONY: run
run: ## Run the controller against the current kubeconfig
	$(GO) run $(GOFLAGS) ./cmd/main.go

.PHONY: docker-build
docker-build: ## Build the Docker image
	$(DOCKER) build -t $(IMG) -f Dockerfile .

.PHONY: docker-push
docker-push: ## Push the Docker image
	$(DOCKER) push $(IMG)

.PHONY: deploy-rbac
deploy-rbac: ## Apply RBAC resources
	kubectl apply -f config/rbac/service_account.yaml
	kubectl apply -f config/rbac/role.yaml
	kubectl apply -f config/rbac/role_binding.yaml

.PHONY: deploy-crd
deploy-crd: ## Apply the CRD
	kubectl apply -f config/crd/bases/web.example.com_dummysites.yaml

.PHONY: deploy-controller
deploy-controller: ## Deploy the controller
	kubectl apply -f config/manager/manager.yaml

.PHONY: deploy
deploy: deploy-rbac deploy-crd deploy-controller ## Deploy everything (RBAC, CRD, Controller)

.PHONY: deploy-example
deploy-example: ## Deploy the example DummySite
	kubectl apply -f examples/dummysite-example.yaml

.PHONY: undeploy
undeploy: ## Remove all resources
	kubectl delete -f config/manager/manager.yaml --ignore-not-found
	kubectl delete -f config/crd/bases/web.example.com_dummysites.yaml --ignore-not-found
	kubectl delete -f config/rbac/role_binding.yaml --ignore-not-found
	kubectl delete -f config/rbac/role.yaml --ignore-not-found
	kubectl delete -f config/rbac/service_account.yaml --ignore-not-found

.PHONY: test-dummysite
test-dummysite: ## Test with example.com
	kubectl apply -f config/crd/bases/web.example.com_dummysites.yaml
	kubectl apply -f examples/dummysite-example.yaml
	@echo "Waiting for controller to process..."
	@sleep 5
	kubectl get dummysite example-site -o yaml
	kubectl get deployment example-site-deployment
	kubectl get service example-site-service
	kubectl get httproute example-site-httproute

.PHONY: clean
clean: ## Clean up build artifacts
	rm -rf bin/

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-25s\033[0m %s\n", $$1, $$2}'