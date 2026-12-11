# DummySite Kubernetes Controller

Контроллер, который зеркалирует любой сайт и разворачивает его в кластере через Envoy Gateway.

## Что создаётся

```
DummySite (CRD)
    │
    ▼
DummySite Controller
    │
    ├── ConfigMap <name>-html          (фetched HTML)
    ├── ConfigMap <name>-nginx-config  (nginx config с routePrefix)
    ├── Deployment <name>-deployment   (nginx:alpine)
    ├── Service  <name>-service        (ClusterIP)
    └── HTTPRoute <name>-httproute     (→ Gateway eg, prefix /dummysite)
```

## Быстрый старт

```bash
# 1. RBAC
kubectl apply -f config/rbac/service_account.yaml
kubectl apply -f config/rbac/role.yaml
kubectl apply -f config/rbac/role_binding.yaml

# 2. Контроллер
kubectl apply -f config/manager/manager.yaml

# 3. CRD
kubectl apply -f config/crd/bases/web.example.com_dummysites.yaml

# 4. DummySite
kubectl apply -f examples/dummysite-example.yaml

# 5. Проверка
kubectl get dummysite example-site -o yaml
kubectl get httproute example-site-httproute -o yaml
```

## API

### DummySiteSpec

| Поле | Тип | Обязательно | Описание |
|------|-----|-------------|----------|
| `websiteUrl` | string | Да | URL сайта (http:// или https://) |
| `routePrefix` | string | Нет | Префикс пути (по умолчанию `/dummysite`). Можно `/mummysite`, `/zummysite` и т.д. |

При изменении `routePrefix` контроллер пересоздаст nginx config и HTTPRoute.

### Пример с кастомным префиксом

```yaml
apiVersion: web.example.com/v1alpha1
kind: DummySite
metadata:
  name: my-site
spec:
  websiteUrl: "https://example.com/"
  routePrefix: "/mummysite"
```

Сайт будет доступен по `http://<gateway>/mummysite`.
