#!/bin/bash
# Functional TLS verification via nmap ssl-enum-ciphers - changed profile.
# Reads expected profile type from the tls-profile-expected ConfigMap.
set -euo pipefail

fail() { echo "FAIL: $1"; exit 1; }

NMAP_PROFILE=$(oc get configmap tls-profile-expected -n "$NAMESPACE" -o jsonpath='{.data.nmap_profile}')
echo "Verifying nmap profile: $NMAP_PROFILE"

# Verify TLS profile in nmap ssl-enum-ciphers output.
# Args: $1=nmap output, $2=ports (comma-separated), $3=expected_profile, $4=description
verify_nmap_tls_profile() {
  local result="$1" ports="$2" expected="$3" description="$4"

  for port in ${ports//,/ }; do
    local port_section
    port_section=$(echo "$result" | grep -A 50 "${port}/tcp" || true)
    if [ -z "$port_section" ]; then
      fail "$description: port $port not found in nmap output"
    fi

    if [ "$expected" = "modern" ]; then
      echo "$port_section" | grep "TLSv1.3" || fail "$description: port $port missing TLSv1.3"
      if echo "$port_section" | head -30 | grep -q "TLSv1.2"; then
        fail "$description: port $port still accepting TLSv1.2 under Modern profile"
      fi
    elif [ "$expected" = "custom-tls10" ]; then
      # Custom TLS 1.0 with GCM ciphers: collector should still negotiate TLS 1.2+
      # because the GCM ciphers require TLS 1.2. Just verify TLS is working.
      echo "$port_section" | grep -E "TLSv1\.[23]" \
        || fail "$description: port $port not offering TLS 1.2 or 1.3"
    fi
  done

  echo "PASS: $description (ports $ports, profile=$expected)"
}

# Recreate the tls-scanner pod when it is gone, not running or being deleted.
ensure_tls_scanner() {
  local state
  state=$(kubectl get pod tls-scanner -n "$NAMESPACE" \
    -o jsonpath='{.status.phase}{.metadata.deletionTimestamp}' 2>/dev/null || true)
  [ "$state" = "Running" ] && return 0
  echo "Recreating tls-scanner pod (state: '${state:-not found}')"
  kubectl delete pod tls-scanner -n "$NAMESPACE" --force --grace-period=0 --ignore-not-found || return 1
  kubectl wait --for=delete pod/tls-scanner -n "$NAMESPACE" --timeout=1m || return 1
  kubectl apply -f 00-install-tls-scanner.yaml -n "$NAMESPACE" || return 1
  kubectl wait --for=condition=Ready pod/tls-scanner -n "$NAMESPACE" --timeout=2m
}

# Name, UID and deletion time of each pod in the namespace (the scanner and the collector).
pod_state() {
  kubectl get pods -n "$NAMESPACE" \
    -o jsonpath='{range .items[*]}{.metadata.name} {.metadata.uid} {.metadata.deletionTimestamp}{"\n"}{end}' 2>/dev/null || true
}

# Get collector service cluster IP for nmap scan (more reliable than pod IP across nodes)
COLLECTOR_IP=$(kubectl get service tls-profile-test-collector -n "$NAMESPACE" \
  -o jsonpath='{.spec.clusterIP}')

# On OpenShift the profile change also rolls out a new kubelet config, which drains every node, so the
# scanner or collector pod can be removed during a scan. Scan again until no pod changed during a scan.
DEADLINE=$((SECONDS + 600))
while :; do
  CHECK_OUT=""
  CHECK_RC=1
  NMAP_OUT=""
  BEFORE=""
  AFTER=""
  if ensure_tls_scanner && kubectl rollout status deployment/tls-profile-test-collector -n "$NAMESPACE" --timeout=2m; then
    BEFORE=$(pod_state)
    CHECK_RC=0
    CHECK_OUT=$(kubectl exec tls-scanner -n "$NAMESPACE" -- \
      tls-scanner -host tls-profile-test-collector -port 4317 2>&1) || CHECK_RC=$?
    NMAP_OUT=$(kubectl exec tls-scanner -n "$NAMESPACE" -- \
      nmap -Pn --script ssl-enum-ciphers -p 4317 "$COLLECTOR_IP" 2>&1) || true
    AFTER=$(pod_state)
  fi
  if [ -n "$BEFORE" ] && [ "$BEFORE" = "$AFTER" ] && ! echo "$AFTER" | awk 'NF > 2 { found = 1 } END { exit !found }' \
    && echo "$CHECK_OUT" | grep -q "4317/tcp open" && echo "$NMAP_OUT" | grep -q "4317/tcp open"; then
    break
  fi
  if [ "$SECONDS" -ge "$DEADLINE" ]; then
    echo "Timed out waiting for a scan during which no pod changed, checking the last scan as it is"
    break
  fi
  echo "The scan did not reach the collector port or a pod changed during it, scanning again in 10s"
  echo "Pods before: ${BEFORE:-none}"
  echo "Pods after: ${AFTER:-none}"
  sleep 10
done

[ -n "$BEFORE" ] || fail "no scan ran before the deadline: the scanner pod or the collector Deployment was not ready"

# Functional TLS check
echo "$CHECK_OUT"
[ "$CHECK_RC" -eq 0 ] || fail "TLS check failed on collector:4317"
echo "PASS: collector:4317 TLS functional"

# nmap verification
echo "=== nmap ssl-enum-ciphers: Collector gRPC ($COLLECTOR_IP ports 4317) ==="
echo "$NMAP_OUT"
verify_nmap_tls_profile "$NMAP_OUT" "4317" "$NMAP_PROFILE" "Collector gRPC"

echo "PASS: Changed profile verified via nmap ($NMAP_PROFILE)"
