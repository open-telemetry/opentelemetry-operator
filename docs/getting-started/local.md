# Running the operator in a local cluster

To run the operator locally with working webhooks (served by cert-manager), deploy it
into a local `kind` cluster using the `prepare-e2e` target. (If you only want to run the
operator binary against an existing cluster without webhooks, see
[Deployment with webhooks](../../CONTRIBUTING.md#deployment-with-webhooks).)

This guide is scoped to running the operator in a local cluster. For unit tests and the
e2e suites, see [Testing](../../CONTRIBUTING.md#testing).

## Prerequisites

- Docker (or a compatible container runtime)
- `go` and `kubectl`

## Start the cluster and deploy the operator

`make prepare-e2e` installs the tools it needs (`kind`, `chainsaw`, `kustomize`,
`operator-sdk`) into `bin/`, creates a `kind` cluster named `otel-operator`, installs
cert-manager, builds and loads the operator images, and deploys the operator. The first
run takes several minutes while images and Go modules download; re-running it reuses the
existing cluster and rebuilds the images.

```bash
make prepare-e2e
kubectl -n opentelemetry-operator-system get pods
```

If your checkout has no git tags (for example a shallow clone), pass `VERSION` explicitly
so the image tag is non-empty:

```bash
VERSION=0.0.0 make prepare-e2e
```

Wait for the controller manager pod to become `Running`:

```text
NAME                                                          READY   STATUS    RESTARTS   AGE
opentelemetry-operator-controller-manager-...                 1/1     Running   0          ...
```

## Rebuild after changing code

After editing the operator, run `make prepare-e2e` again and restart the deployment so
the pod picks up the newly loaded image:

```bash
make prepare-e2e
kubectl -n opentelemetry-operator-system rollout restart deployment/opentelemetry-operator-controller-manager
kubectl -n opentelemetry-operator-system rollout status deployment/opentelemetry-operator-controller-manager
```

Changes to pod templates only apply to newly created pods, since injection happens at pod
creation time.

## Reset and clean up

`make prepare-e2e` edits files under `config/` and `bundle/` to point at local images. Do
not commit those changes. Run `make reset` twice (the first pass restores `config/` and
regenerates `bundle/`, and the second clears the image flags in `bundle/`), then stop the
cluster when finished:

```bash
make reset
make reset
git status
make stop-kind
```

## Troubleshooting

- `Bind for 0.0.0.0:80 failed: port is already allocated`: the `kind-*.yaml` files map
  ports 80 and 443 to your host. Stop anything else bound to those ports, including
  another `kind` cluster.
- `failed calling webhook ...: context deadline exceeded`: the operator just restarted;
  wait a moment and retry.
- The operator does not reconcile for a couple of minutes after a restart: the new pod is
  waiting for the leader lease (137 seconds in `internal/operator/setup.go`). Check
  `kubectl -n opentelemetry-operator-system logs deployment/opentelemetry-operator-controller-manager --tail=5`.
