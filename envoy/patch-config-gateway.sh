#!/usr/bin/env bash
#
# Points Knative's config-gateway ConfigMap at the Envoy Gateway data plane
# and enables the HTTPRouteRequestTimeout feature.
#
# The Envoy data-plane Service name ends with a per-cluster hash
# (envoy-envoy-gateway-system-eg-<hash>), so config-gateway cannot be a fully
# static manifest. This script derives the name, patches both
# external-gateways and local-gateways, and restarts the controller only when
# something actually changed (idempotent).
#
# Usage:  bash patch-config-gateway.sh

set -euo pipefail

GW_NS=envoy-gateway-system
GW_NAME=eg
KNATIVE_NS=knative-serving

# 1. Derive the Envoy data-plane Service name (the suffix is a hash).
DP_SVC=$(kubectl -n "$GW_NS" get svc --no-headers \
    -o custom-columns=NAME:.metadata.name | grep -m1 "^envoy-${GW_NS}-${GW_NAME}-" || true)
if [ -z "$DP_SVC" ]; then
    echo "error: Envoy data-plane Service for Gateway ${GW_NS}/${GW_NAME} not found;" >&2
    echo "       install Envoy Gateway and create the Gateway first." >&2
    exit 1
fi
echo "Envoy data-plane service: ${GW_NS}/${DP_SVC}"

# 2. Patch config-gateway: both entries point at the Envoy Gateway and enable
#    request timeouts, so Knative renders timeouts.request: "0s" on the
#    HTTPRoutes it manages (no 504 on wake-from-zero cold starts).
VAL="- class: envoy\n  gateway: ${GW_NS}/${GW_NAME}\n  service: ${GW_NS}/${DP_SVC}\n  supported-features:\n  - HTTPRouteRequestTimeout\n"
PATCH="{\"data\":{\"external-gateways\":\"${VAL}\",\"local-gateways\":\"${VAL}\"}}"
OUT=$(kubectl -n "$KNATIVE_NS" patch cm config-gateway --type=merge -p "$PATCH")
echo "$OUT"

# 3. Restart the controller only if the ConfigMap actually changed.
case "$OUT" in
    *"no change"*)
        echo "config-gateway already correct, no restart needed."
        ;;
    *)
        kubectl -n "$KNATIVE_NS" rollout restart deploy/net-gateway-api-controller
        kubectl -n "$KNATIVE_NS" rollout status deploy/net-gateway-api-controller --timeout=120s
        ;;
esac
echo "done."