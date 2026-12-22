#!/bin/bash
# Verifies that user-specified TLS values are preserved during ConfigMap generation.
# TLS defaults are applied at reconciliation time but should NOT overwrite user-specified values.
set -euo pipefail

fail() { echo "FAIL: $1"; exit 1; }

# The operator creates the ConfigMap after the Deployment, and collector A's Deployment of the same
# name is garbage-collected in the background, so wait for the otlp http tls block of collector B.
DEADLINE=$((SECONDS + 120))
while :; do
  CM_NAME=$(kubectl get deployment tls-profile-test-collector -n "$NAMESPACE" --request-timeout=10s \
    -o jsonpath='{.spec.template.spec.volumes[?(@.name=="otc-internal")].configMap.name}' 2>/dev/null || true)
  CM_YAML=""
  if [ -n "$CM_NAME" ]; then
    CM_YAML=$(kubectl get configmap "$CM_NAME" -n "$NAMESPACE" --request-timeout=10s -o jsonpath='{.data.collector\.yaml}' 2>/dev/null || true)
  fi
  CONFIG=""
  if [ -n "$CM_YAML" ]; then
    # Convert the collector.yaml of the ConfigMap from YAML to JSON
    CONFIG=$(echo "$CM_YAML" | yq -o json)
    if echo "$CONFIG" | jq -e '.receivers.otlp.protocols.http.tls' >/dev/null; then
      break
    fi
  fi
  if [ "$SECONDS" -ge "$DEADLINE" ]; then
    echo "Timed out waiting for a collector ConfigMap with the otlp http tls block, checking '$CM_NAME' as it is"
    break
  fi
  echo "Waiting for the collector ConfigMap (deployment volume references '$CM_NAME')"
  sleep 2
done
[ -n "$CM_NAME" ] || fail "collector ConfigMap not found in deployment volume spec"
[ -n "$CONFIG" ] || fail "collector ConfigMap $CM_NAME not found"

# --- gRPC: user set min_version="1.3", did NOT set cipher_suites ---

GRPC_MIN=$(echo "$CONFIG" | jq -r '.receivers.otlp.protocols.grpc.tls.min_version // empty')
[ "$GRPC_MIN" = "1.3" ] || fail "otlp.grpc.tls.min_version: expected '1.3' (user value), got '$GRPC_MIN'"

# Cipher suites: user didn't set them, so cluster value should be injected.
GRPC_CIPHERS=$(echo "$CONFIG" | jq '.receivers.otlp.protocols.grpc.tls.cipher_suites')
[ "$GRPC_CIPHERS" != "null" ] && [ "$GRPC_CIPHERS" != "[]" ] \
  || fail "otlp.grpc.tls.cipher_suites: expected cluster ciphers injected, got '$GRPC_CIPHERS'"

# Curve preferences: user set them to ["P384"], should be preserved.
GRPC_CURVES=$(echo "$CONFIG" | jq -c '.receivers.otlp.protocols.grpc.tls.curve_preferences')
[ "$GRPC_CURVES" = '["P384"]' ] \
  || fail "otlp.grpc.tls.curve_preferences: expected '[\"P384\"]' (user value), got '$GRPC_CURVES'"

# --- HTTP: user set cipher_suites, did NOT set min_version ---

HTTP_MIN=$(echo "$CONFIG" | jq -r '.receivers.otlp.protocols.http.tls.min_version // empty')
[ "$HTTP_MIN" = "1.2" ] || fail "otlp.http.tls.min_version: expected '1.2' (cluster value), got '$HTTP_MIN'"

# Cipher suites: user set them to ["TLS_AES_128_GCM_SHA256"], should be preserved
HTTP_CIPHERS=$(echo "$CONFIG" | jq -c '.receivers.otlp.protocols.http.tls.cipher_suites')
[ "$HTTP_CIPHERS" = '["TLS_AES_128_GCM_SHA256"]' ] \
  || fail "otlp.http.tls.cipher_suites: expected '[\"TLS_AES_128_GCM_SHA256\"]' (user value), got '$HTTP_CIPHERS'"

# Curve preferences: user didn't set them, so cluster groups should be injected.
HTTP_CURVES=$(echo "$CONFIG" | jq -c '.receivers.otlp.protocols.http.tls.curve_preferences')
[ "$HTTP_CURVES" = '["X25519MLKEM768","X25519","P256","P384"]' ] \
  || fail "otlp.http.tls.curve_preferences: expected cluster groups injected, got '$HTTP_CURVES'"

echo "PASS: User TLS override verification"
