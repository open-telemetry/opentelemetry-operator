# Run e2e tests for httpRoute
.PHONY: e2e-httproute
e2e-httproute: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e/httpRoute --report-name e2e-httproute
# Current Operator version
VERSION ?= $(shell git describe --tags --match 'v*' | sed 's/^v//')
VERSION_DATE ?= $(shell date -u +'%Y-%m-%dT%H:%M:%SZ')
VERSION_PKG ?= github.com/open-telemetry/opentelemetry-operator/internal/version
TARGETALLOCATOR_VERSION_PKG ?= github.com/open-telemetry/opentelemetry-operator/cmd/otel-allocator/internal/version
OTELCOL_VERSION ?= "$(shell awk -F= '/^opentelemetry-collector=/ {print $$2}' versions.txt)"
OPERATOR_VERSION ?= "$(shell awk -F= '/^operator=/ {print $$2}' versions.txt)"
TARGETALLOCATOR_VERSION ?= $(shell awk -F= '/^targetallocator=/ {print $$2}' versions.txt)
OPERATOR_OPAMP_BRIDGE_VERSION ?= "$(shell awk -F= '/^operator-opamp-bridge/ {print $$2}' versions.txt)"
DEFAULT_INSTRUMENTATION_JAVA_VERSION ?= "$(shell awk -F= '/^autoinstrumentation-java=/ {print $$2}' versions.txt)"
DEFAULT_INSTRUMENTATION_NODEJS_VERSION ?= "$(shell awk -F= '/^autoinstrumentation-nodejs=/ {print $$2}' versions.txt)"
DEFAULT_INSTRUMENTATION_PHP_VERSION ?= "$(shell awk -F= '/^autoinstrumentation-php=/ {print $$2}' versions.txt)"
DEFAULT_INSTRUMENTATION_PYTHON_VERSION ?= "$(shell awk -F= '/^autoinstrumentation-python=/ {print $$2}' versions.txt)"
DEFAULT_INSTRUMENTATION_RUBY_VERSION ?= "$(shell awk -F= '/^autoinstrumentation-ruby=/ {print $$2}' versions.txt)"
DEFAULT_INSTRUMENTATION_DOTNET_VERSION ?= "$(shell awk -F= '/^autoinstrumentation-dotnet=/ {print $$2}' versions.txt)"
DEFAULT_INSTRUMENTATION_GO_VERSION ?= "$(shell awk -F= '/^autoinstrumentation-go=/ {print $$2}' versions.txt)"
DEFAULT_INSTRUMENTATION_APACHE_HTTPD_VERSION ?= "$(shell awk -F= '/^autoinstrumentation-apache-httpd=/ {print $$2}' versions.txt)"
DEFAULT_INSTRUMENTATION_NGINX_VERSION ?= "$(shell awk -F= '/^autoinstrumentation-nginx=/ {print $$2}' versions.txt)"

# Actual versions used for publishing instrumentation images
INSTRUMENTATION_JAVA_VERSION ?= "$(shell cat autoinstrumentation/java/version.txt)"
INSTRUMENTATION_NODEJS_VERSION ?= "$(shell grep -o '"@opentelemetry/auto-instrumentations-node": "[^"]*' autoinstrumentation/nodejs/package.json | cut -d'"' -f4)"
INSTRUMENTATION_PYTHON_VERSION ?= "$(shell grep -o '^opentelemetry-instrumentation==[^ ]*' autoinstrumentation/python/requirements.txt | cut -d'=' -f3)"
INSTRUMENTATION_DOTNET_VERSION ?= "$(shell cat autoinstrumentation/dotnet/version.txt)"
INSTRUMENTATION_DOTNET_INJECTOR_VERSION ?= "$(shell cat autoinstrumentation/dotnet/injector-version.txt)"
INSTRUMENTATION_APACHE_HTTPD_VERSION ?= "$(shell cat autoinstrumentation/apache-httpd/version.txt)"

# Operator-owned build revisions appended to the published image tags (see autoinstrumentation/README.md).
# Nginx shares the apache-httpd image and therefore its revision.
INSTRUMENTATION_JAVA_REVISION ?= "$(shell cat autoinstrumentation/java/revision.txt)"
INSTRUMENTATION_NODEJS_REVISION ?= "$(shell cat autoinstrumentation/nodejs/revision.txt)"
INSTRUMENTATION_PYTHON_REVISION ?= "$(shell cat autoinstrumentation/python/revision.txt)"
INSTRUMENTATION_DOTNET_REVISION ?= "$(shell cat autoinstrumentation/dotnet/revision.txt)"
INSTRUMENTATION_APACHE_HTTPD_REVISION ?= "$(shell cat autoinstrumentation/apache-httpd/revision.txt)"

COMMON_LDFLAGS ?= -s -w
OPERATOR_LDFLAGS ?= -X ${VERSION_PKG}.version=${VERSION}\
	-X ${VERSION_PKG}.buildDate=${VERSION_DATE}\
	-X ${VERSION_PKG}.otelCol=${OTELCOL_VERSION}\
	-X ${VERSION_PKG}.targetAllocator=${TARGETALLOCATOR_VERSION}\
	-X ${VERSION_PKG}.operatorOpAMPBridge=${OPERATOR_OPAMP_BRIDGE_VERSION}\
	-X ${VERSION_PKG}.autoInstrumentationJava=${DEFAULT_INSTRUMENTATION_JAVA_VERSION}\
	-X ${VERSION_PKG}.autoInstrumentationNodeJS=${DEFAULT_INSTRUMENTATION_NODEJS_VERSION}\
	-X ${VERSION_PKG}.autoInstrumentationPython=${DEFAULT_INSTRUMENTATION_PYTHON_VERSION}\
	-X ${VERSION_PKG}.autoInstrumentationRuby=${DEFAULT_INSTRUMENTATION_RUBY_VERSION}\
	-X ${VERSION_PKG}.autoInstrumentationDotNet=${DEFAULT_INSTRUMENTATION_DOTNET_VERSION}\
	-X ${VERSION_PKG}.autoInstrumentationGo=${DEFAULT_INSTRUMENTATION_GO_VERSION}\
	-X ${VERSION_PKG}.autoInstrumentationPhp=${DEFAULT_INSTRUMENTATION_PHP_VERSION}\
	-X ${VERSION_PKG}.autoInstrumentationApacheHttpd=${DEFAULT_INSTRUMENTATION_APACHE_HTTPD_VERSION}\
	-X ${VERSION_PKG}.autoInstrumentationNginx=${DEFAULT_INSTRUMENTATION_NGINX_VERSION}
ARCH ?= $(shell go env GOARCH)
ifeq ($(shell uname), Darwin)
  SED_INPLACE := sed -i ''
else
  SED_INPLACE := sed -i
endif

# Image URL to use all building/pushing image targets
DOCKER_USER ?= open-telemetry
IMG_PREFIX ?= ghcr.io/${DOCKER_USER}/opentelemetry-operator
IMG_REPO ?= opentelemetry-operator
IMG ?= ${IMG_PREFIX}/${IMG_REPO}:${VERSION}
BUNDLE_IMG ?= ${IMG_PREFIX}/${IMG_REPO}-bundle:${VERSION}

TARGETALLOCATOR_IMG_REPO ?= target-allocator
TARGETALLOCATOR_IMG ?= ${IMG_PREFIX}/${TARGETALLOCATOR_IMG_REPO}:$(addprefix v,${VERSION})

OPERATOROPAMPBRIDGE_IMG_REPO ?= operator-opamp-bridge
OPERATOROPAMPBRIDGE_IMG ?= ${IMG_PREFIX}/${OPERATOROPAMPBRIDGE_IMG_REPO}:$(addprefix v,${VERSION})

# E2E test app images (tests/test-e2e-apps). Their manifests reference the images
# published from main (ghcr.io/open-telemetry/opentelemetry-operator/e2e-test-app-*:main),
# so the prefix is fixed and independent of IMG_PREFIX. Building locally tags images
# exactly as the manifests reference them; loading them into kind then shadows the
# registry versions, letting tests run against local changes before they are merged
# and published.
TEST_E2E_APPS_IMG_PREFIX ?= ghcr.io/open-telemetry/opentelemetry-operator
TEST_E2E_APPS ?= apache-httpd bridge-server dotnet golang java metrics-basic-auth nodejs otlp-sink php python ruby
# The otlp-sink is deployed by the Go e2e helpers rather than by a manifest, so unlike
# the other test apps its image is passed to the tests instead of being written into a
# manifest. Derived from the prefix above so overriding it covers the sink too.
OTLPSINK_IMG ?= $(TEST_E2E_APPS_IMG_PREFIX)/e2e-test-app-otlp-sink:main

COLLECTOR_IMG ?= ghcr.io/open-telemetry/opentelemetry-collector-releases/opentelemetry-collector:$(subst ",,$(OTELCOL_VERSION))

INSTRUMENTATION_JAVA_IMG_REPO ?= autoinstrumentation-java
INSTRUMENTATION_JAVA_IMG ?= ${IMG_PREFIX}/${INSTRUMENTATION_JAVA_IMG_REPO}:${INSTRUMENTATION_JAVA_VERSION}-${INSTRUMENTATION_JAVA_REVISION}

INSTRUMENTATION_NODEJS_IMG_REPO ?= autoinstrumentation-nodejs
INSTRUMENTATION_NODEJS_IMG ?= ${IMG_PREFIX}/${INSTRUMENTATION_NODEJS_IMG_REPO}:${INSTRUMENTATION_NODEJS_VERSION}-${INSTRUMENTATION_NODEJS_REVISION}

INSTRUMENTATION_PYTHON_IMG_REPO ?= autoinstrumentation-python
INSTRUMENTATION_PYTHON_IMG ?= ${IMG_PREFIX}/${INSTRUMENTATION_PYTHON_IMG_REPO}:${INSTRUMENTATION_PYTHON_VERSION}-${INSTRUMENTATION_PYTHON_REVISION}

INSTRUMENTATION_DOTNET_IMG_REPO ?= autoinstrumentation-dotnet
INSTRUMENTATION_DOTNET_IMG ?= ${IMG_PREFIX}/${INSTRUMENTATION_DOTNET_IMG_REPO}:${INSTRUMENTATION_DOTNET_VERSION}-${INSTRUMENTATION_DOTNET_REVISION}

INSTRUMENTATION_APACHE_HTTPD_IMG_REPO ?= autoinstrumentation-apache-httpd
INSTRUMENTATION_APACHE_HTTPD_IMG ?= ${IMG_PREFIX}/${INSTRUMENTATION_APACHE_HTTPD_IMG_REPO}:${INSTRUMENTATION_APACHE_HTTPD_VERSION}-${INSTRUMENTATION_APACHE_HTTPD_REVISION}

MUSTGATHER_IMG ?= ${IMG_PREFIX}/must-gather

# Get the currently used golang install path (in GOPATH/bin, unless GOBIN is set)
ifeq (,$(shell go env GOBIN))
GOBIN=$(shell go env GOPATH)/bin
else
GOBIN=$(shell go env GOBIN)
endif

# by default, do not run the manager with webhooks enabled. This only affects local runs, not the build or in-cluster deployments.
ENABLE_WEBHOOKS ?= false

# Additional flags for go test command
GOTEST_EXTRA_OPTS ?=

# If we are running in CI, run go test in verbose mode
ifeq (,$(CI))
GOTEST_OPTS=-race $(if $(GOTEST_EXTRA_OPTS),$(GOTEST_EXTRA_OPTS))
else
GOTEST_OPTS=-race -v $(if $(GOTEST_EXTRA_OPTS),$(GOTEST_EXTRA_OPTS))
endif

# Unit-test coverage profile. Generated automatically in CI (where the workflow
# uploads coverage.out to Codecov) and on demand locally with
# `make test GOTEST_COVER=true`. coverage.out is matched by the *.out entry in
# .gitignore. -covermode=atomic is required for correct counts under -race.
GOTEST_COVER ?= $(if $(CI),true,)
ifeq ($(GOTEST_COVER),true)
GOTEST_COVER_OPTS = -coverprofile=coverage.out -covermode=atomic
# The target allocator integration tests live in a separate module (so the
# collector/receiver deps stay out of the TA binary) and exercise the real TA
# code from the main module. -coverpkg attributes that coverage to the
# otel-allocator packages; the profile is written to the repo root ($(CURDIR))
# because the recipe cds into the module directory.
GOTEST_COVER_INTEGRATION_OPTS = -coverprofile=$(CURDIR)/coverage-integration.out -covermode=atomic -coverpkg=github.com/open-telemetry/opentelemetry-operator/cmd/otel-allocator/...
endif

START_KIND_CLUSTER ?= true

KUBE_VERSION ?= 1.37
KIND_CONFIG ?= kind-$(KUBE_VERSION).yaml
KIND_CLUSTER_NAME ?= "otel-operator"
CHAINSAW_SELECTOR := $(shell [ "$(shell printf '%s\n' "$(KUBE_VERSION)" "1.29" | sort -V | head -n1)" = "1.29" ] && echo "--selector sidecar=native" || echo "--selector sidecar=legacy")

OPERATOR_SDK_VERSION ?= 1.29.0

CERTMANAGER_VERSION ?= 1.10.0

ifndef ignore-not-found
  ignore-not-found = false
endif

## Location to install dependencies to
LOCALBIN ?= $(shell pwd)/bin
$(LOCALBIN):
	mkdir -p $(LOCALBIN)

# CHANNELS define the bundle channels used in the bundle.
# Add a new line here if you would like to change its default config. (E.g CHANNELS = "candidate,fast,stable")
# To re-generate a bundle for other specific channels without changing the standard setup, you can:
# - use the CHANNELS as arg of the bundle target (e.g make bundle CHANNELS=candidate,fast,stable)
# - use environment variables to overwrite this value (e.g export CHANNELS="candidate,fast,stable")
ifneq ($(origin CHANNELS), undefined)
BUNDLE_CHANNELS := --channels=$(CHANNELS)
endif

# DEFAULT_CHANNEL defines the default channel used in the bundle.
# Add a new line here if you would like to change its default config. (E.g DEFAULT_CHANNEL = "stable")
# To re-generate a bundle for any other default channel without changing the default setup, you can:
# - use the DEFAULT_CHANNEL as arg of the bundle target (e.g make bundle DEFAULT_CHANNEL=stable)
# - use environment variables to overwrite this value (e.g export DEFAULT_CHANNEL="stable")
ifneq ($(origin DEFAULT_CHANNEL), undefined)
BUNDLE_DEFAULT_CHANNEL := --default-channel=$(DEFAULT_CHANNEL)
endif
BUNDLE_METADATA_OPTS ?= $(BUNDLE_CHANNELS) $(BUNDLE_DEFAULT_CHANNEL)

# BUNDLE_GEN_FLAGS are the flags passed to the operator-sdk generate bundle command
BUNDLE_GEN_FLAGS ?= -q --overwrite --version $(OPERATOR_VERSION) $(BUNDLE_METADATA_OPTS)

# USE_IMAGE_DIGESTS defines if images are resolved via tags or digests
# You can enable this value if you would like to use SHA Based Digests
# To enable set flag to true
USE_IMAGE_DIGESTS ?= false
ifeq ($(USE_IMAGE_DIGESTS), true)
	BUNDLE_GEN_FLAGS += --use-image-digests
endif
MANIFEST_DIR ?= config/crd/bases

# kubectl apply does not work on large CRDs.
CRD_OPTIONS ?= "crd:generateEmbeddedObjectMeta=true,maxDescLen=0"

# Choose which version to generate
BUNDLE_VARIANT ?= community
BUNDLE_DIR = ./bundle/$(BUNDLE_VARIANT)
MANIFESTS_DIR = config/manifests/$(BUNDLE_VARIANT)
BUNDLE_BUILD_GEN_FLAGS ?= $(BUNDLE_GEN_FLAGS) --output-dir . --kustomize-dir ../../$(MANIFESTS_DIR)

MIN_KUBERNETES_VERSION ?= 1.25.0
MIN_OPENSHIFT_VERSION ?= 4.12

## Directories of all Go modules in the repository, root first. The ./... patterns of
## the root module do not descend into nested modules, so anything that has to happen
## per module iterates over this list. Hidden directories (.git, worktrees, ...) are
## skipped.
GO_MODULE_DIRS ?= $(shell find . -path './.*' -prune -o -name go.mod -print | sed 's|/go\.mod$$||' | sort)

## On MacOS, use gsed instead of sed, to make sed behavior
## consistent with Linux.
SED ?= $(shell which gsed 2>/dev/null || which sed)

.DEFAULT_GOAL := help
# Show this help message
.PHONY: help
help: 
	@echo -e "\033[1;3;34mOpenTelemetry Operator.\033[0m\n"
	@echo 'Usage: make [target]'
	@echo ''
	@echo 'Targets:'
	@awk '\
	BEGIN { desc="" } \
	/^##@/ { \
		printf "\n\033[1m%s\033[0m\n", substr($$0, 5); \
		next \
	} \
	/^# / { \
		desc = substr($$0, 3); \
		next \
	} \
	/^[a-zA-Z_0-9\/-]+:/ { \
		target = $$1; \
		sub(/:.*/, "", target); \
		if (!seen[target]++) { \
			printf "  \033[36m%-40s\033[0m %s\n", target, (desc ? desc : "(no description)"); \
		} \
		desc = ""; \
	} \
	' $(MAKEFILE_LIST)

##@ PR
# Verify generated code, manifests, bundles, and API docs are up to date
.PHONY: ensure-update-is-noop 
ensure-update-is-noop: VERSION=$(OPERATOR_VERSION)
ensure-update-is-noop: DOCKER_USER=open-telemetry
ensure-update-is-noop: set-image-controller update
	@git diff -s --exit-code apis/**/zz_generated.*.go || (echo "Build failed: a model has been changed but the generated resources aren't up to date. Run 'make generate' and update your PR." && exit 1)
	@git diff -s --exit-code bundle config || (echo "Build failed: the bundle, config files has been changed but the generated bundle, config files aren't up to date. Run 'make bundle' and update your PR." && git diff && exit 1)
	@git diff -s --exit-code docs/api || (echo "Build failed: a model has been changed but the generated docs/api/*.md files aren't up to date. Run 'make api-docs' and update your PR." && git diff && exit 1)
	@git diff -s --exit-code docs/collector/supported-components.md || (echo "Build failed: the collector component parsers have been changed but docs/collector/supported-components.md isn't up to date. Run 'make component-docs' and update your PR." && git diff && exit 1)
	@git diff -s --exit-code tests docs/auto-instrumentation || (echo "Build failed: Instrumentation example images are out of date. Run 'make update-example-images' and update your PR." && git diff && exit 1)

# Build manager binary
.PHONY: all
all: manager targetallocator operator-opamp-bridge

##@ Core Build
# Run full CI pipeline (generate, vet, test, and validation). No lint here, as CI runs it separately
.PHONY: ci
ci: generate fmt vet test ensure-update-is-noop

# Update manifests
.PHONY: update
update: generate manifests set-related-images bundle api-docs update-example-images component-docs reset

# Build manager binary
.PHONY: manager
manager: generate
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(ARCH) go build -o bin/manager_${ARCH} -trimpath -ldflags "${COMMON_LDFLAGS} ${OPERATOR_LDFLAGS}" main.go

# Build must-gather diagnostic utility
.PHONY: must-gather
must-gather:
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(ARCH) go build -o bin/must-gather_${ARCH} -trimpath -ldflags "${COMMON_LDFLAGS}" ./cmd/gather/main.go

# Build target allocator binary
.PHONY: targetallocator
targetallocator:
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(ARCH) go build -o cmd/otel-allocator/bin/targetallocator_${ARCH} -trimpath -ldflags "${COMMON_LDFLAGS} -X ${TARGETALLOCATOR_VERSION_PKG}.version=${TARGETALLOCATOR_VERSION}" ./cmd/otel-allocator

# Build opamp bridge binary
.PHONY: operator-opamp-bridge
operator-opamp-bridge: generate
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(ARCH) go build -o cmd/operator-opamp-bridge/bin/opampbridge_${ARCH} -trimpath -ldflags "${COMMON_LDFLAGS} ${OPERATOR_LDFLAGS}" ./cmd/operator-opamp-bridge

# Run against the configured Kubernetes cluster in ~/.kube/config
.PHONY: run
run: generate fmt vet manifests
	ENABLE_WEBHOOKS=$(ENABLE_WEBHOOKS) go run -ldflags "${OPERATOR_LDFLAGS}" ./main.go --zap-devel

# Install CRDs into a cluster
.PHONY: install
install: manifests kustomize
	$(KUSTOMIZE) build config/crd | kubectl apply -f -

# Uninstall CRDs from a cluster
.PHONY: uninstall
uninstall: manifests kustomize
	$(KUSTOMIZE) build config/crd | kubectl delete --ignore-not-found=$(ignore-not-found) -f -

##@ Operator Configuration
# Set the controller image parameters
.PHONY: set-image-controller
set-image-controller: manifests kustomize
	cd config/manager && $(KUSTOMIZE) edit set image controller=${IMG}
	cd config/overlays/openshift && $(KUSTOMIZE) edit set image controller=${IMG}

# Update RELATED_IMAGE env vars in deployment manifests from versions.txt
.PHONY: set-related-images
set-related-images:
	$(SED_INPLACE) 's|opentelemetry-collector:[0-9][0-9a-zA-Z.\-]*|opentelemetry-collector:$(subst ",,$(OTELCOL_VERSION))|' config/manager/manager.yaml config/overlays/openshift/webhook-deployment.yaml
	$(SED_INPLACE) 's|target-allocator:[0-9][0-9a-zA-Z.\-]*|target-allocator:$(TARGETALLOCATOR_VERSION)|' config/manager/manager.yaml config/overlays/openshift/webhook-deployment.yaml

# Add a custom argument to the operator deployment
.PHONY: add-operator-arg
add-operator-arg: PATCH = [{"op":"add","path":"/spec/template/spec/containers/0/args/-","value":"$(OPERATOR_ARG)"}]
add-operator-arg: manifests kustomize
	cd config/manager && $(KUSTOMIZE) edit add patch --kind Deployment --patch '$(PATCH)'

# Set the target allocator image used by the operator
.PHONY: add-image-targetallocator
add-image-targetallocator:
	@$(MAKE) add-operator-arg OPERATOR_ARG=--target-allocator-image=$(TARGETALLOCATOR_IMG)

# Set the collector image used by the operator
.PHONY: add-image-collector
add-image-collector:
	@$(MAKE) add-operator-arg OPERATOR_ARG=--collector-image=$(COLLECTOR_IMG)

# Set auto-instrumentation images for all supported languages
.PHONY: add-image-instrumentation
add-instrumentation-images:
	@$(MAKE) add-operator-arg OPERATOR_ARG=--auto-instrumentation-java-image=$(INSTRUMENTATION_JAVA_IMG)
	@$(MAKE) add-operator-arg OPERATOR_ARG=--auto-instrumentation-nodejs-image=$(INSTRUMENTATION_NODEJS_IMG)
	@$(MAKE) add-operator-arg OPERATOR_ARG=--auto-instrumentation-python-image=$(INSTRUMENTATION_PYTHON_IMG)
	@$(MAKE) add-operator-arg OPERATOR_ARG=--auto-instrumentation-dotnet-image=$(INSTRUMENTATION_DOTNET_IMG)
	@$(MAKE) add-operator-arg OPERATOR_ARG=--auto-instrumentation-apache-httpd-image=$(INSTRUMENTATION_APACHE_HTTPD_IMG)

# Enable Go, PHP auto-instrumentation support in the operator
.PHONY: add-instrumentation-params
add-instrumentation-params:
	@$(MAKE) add-operator-arg OPERATOR_ARG=--enable-go-instrumentation=true
	@$(MAKE) add-operator-arg OPERATOR_ARG=--enable-php-instrumentation=true
	@$(MAKE) add-operator-arg OPERATOR_ARG=--enable-ruby-instrumentation=true

# Enable auto-instrumentation activation via the opentelemetry-injector
.PHONY: add-instrumentation-injector-params
add-instrumentation-injector-params:
	@$(MAKE) add-operator-arg OPERATOR_ARG=--feature-gates=operator.autoinstrumentation.injector

# Enable multi-instrumentation support
.PHONY: add-multi-instrumentation-params
add-multi-instrumentation-params:
	@$(MAKE) add-operator-arg OPERATOR_ARG=--enable-multi-instrumentation

# Set the OpAMP bridge image used by the operator
.PHONY: add-image-opampbridge
add-image-opampbridge:
	@$(MAKE) add-operator-arg OPERATOR_ARG=--operator-opamp-bridge-image=$(OPERATOROPAMPBRIDGE_IMG)

# Add extra RBAC permissions to operator for e2e tests
.PHONY: add-rbac-permissions-to-operator
add-rbac-permissions-to-operator: manifests kustomize
	# Kustomize only allows patches in the folder where the kustomization is located
	# This folder is ignored by .gitignore
	mkdir -p config/rbac/extra-permissions-operator
	cp -r tests/e2e-automatic-rbac/extra-permissions-operator/* config/rbac/extra-permissions-operator
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/clusterresourcequotas.yaml
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/cronjobs.yaml
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/daemonsets.yaml
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/events.yaml
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/extensions.yaml
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/namespaces.yaml
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/namespaces-status.yaml
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/nodes.yaml
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/nodes-proxy.yaml
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/nodes-spec.yaml
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/pod-status.yaml
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/rbac.yaml
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/replicaset.yaml
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/replicationcontrollers.yaml
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/resourcequotas.yaml
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path extra-permissions-operator/leases.yaml

##@ Deploy
# Deploy controller in the current Kubernetes context, configured in ~/.kube/config
.PHONY: deploy
deploy: install-gateway-api-crds set-image-controller
	$(KUSTOMIZE) build config/default | kubectl apply -f -
	kubectl rollout status deployment/opentelemetry-operator-controller-manager -n opentelemetry-operator-system --timeout=300s

# Undeploy controller in the current Kubernetes context, configured in ~/.kube/config
.PHONY: undeploy
undeploy: set-image-controller
	$(KUSTOMIZE) build config/default | kubectl delete --ignore-not-found=$(ignore-not-found) -f -

##@ Deploy without CRDs
# Deploy controller in the current Kubernetes context, configured in ~/.kube/config
.PHONY: deploy-no-crds
deploy-no-crds: set-image-controller
	$(KUSTOMIZE) build config/no-crds | INSTRUMENTATION_JAVA_IMG=$(INSTRUMENTATION_JAVA_IMG) envsubst | kubectl apply -f -
	kubectl rollout status deployment/opentelemetry-operator-controller-manager -n opentelemetry-operator-system --timeout=300s

# Undeploy controller in the current Kubernetes context, configured in ~/.kube/config
.PHONY: undeploy-no-crds
undeploy-no-crds: set-image-controller
	$(KUSTOMIZE) build config/no-crds | kubectl delete --ignore-not-found=$(ignore-not-found) -f -

##@ Standalone OpAMP Bridge (no operator / CRDs required)

STANDALONE_BRIDGE_MANIFESTS ?= cmd/operator-opamp-bridge/manifests/standalone

# Deploy the standalone OpAMP bridge into the current Kubernetes context.
# Does not require the operator, CRDs, or cert-manager.
.PHONY: deploy-standalone-bridge
deploy-standalone-bridge: kustomize
	cd $(STANDALONE_BRIDGE_MANIFESTS) && $(KUSTOMIZE) edit set image operator-opamp-bridge=${OPERATOROPAMPBRIDGE_IMG}
	$(KUSTOMIZE) build $(STANDALONE_BRIDGE_MANIFESTS) | kubectl apply -f -
	kubectl rollout status deployment/otel-opamp-bridge-standalone -n opentelemetry-opamp-bridge --timeout=120s

# Undeploy the standalone OpAMP bridge from the current Kubernetes context.
.PHONY: undeploy-standalone-bridge
undeploy-standalone-bridge: kustomize
	$(KUSTOMIZE) build $(STANDALONE_BRIDGE_MANIFESTS) | kubectl delete --ignore-not-found=true -f -

# Build, load, and deploy the standalone bridge to a kind cluster.
# Assumes a kind cluster is already running (use start-kind first).
.PHONY: deploy-standalone-bridge-kind
deploy-standalone-bridge-kind: load-image-operator-opamp-bridge deploy-standalone-bridge

# Generates the released manifests
.PHONY: release-artifacts
release-artifacts: set-image-controller
	mkdir -p dist
	$(KUSTOMIZE) build config/default -o dist/opentelemetry-operator.yaml
	$(KUSTOMIZE) build config/overlays/openshift -o dist/opentelemetry-operator-openshift.yaml

# Generate manifests e.g. CRD, RBAC etc.
# apis/ is a nested Go module, which the "./..." pattern does not descend into, so
# controller-gen only sees the CRD types as an imported dependency. Passing ./apis/...
# explicitly loads them as source roots, keeping generation deterministic even when a
# stray copy of the apis module exists on disk (e.g. a git worktree under .claude/),
# which can otherwise shadow the types and silently drop fields from the CRDs.
.PHONY: manifests
manifests: controller-gen
	$(CONTROLLER_GEN) $(CRD_OPTIONS) rbac:roleName=manager-role webhook paths="./..." paths="./apis/..." output:crd:artifacts:config=${MANIFEST_DIR}

# Run tests in every Go module in the repository, including the in-process target
# allocator integration tests (they need no cluster or network, so they run
# unconditionally here).
.PHONY: test
test: gotestsum
	ENVTEST_K8S_VERSION=$(KUBE_VERSION) $(GOTESTSUM) -- ${GOTEST_OPTS} ${GOTEST_COVER_OPTS} ./...
	@set -e; for dir in $(GO_MODULE_DIRS); do \
		if [ "$$dir" != "." ] && [ "$$dir" != "./cmd/otel-allocator/integrationtest" ]; then \
			echo "Running tests in $$dir"; \
			(cd $$dir && $(GOTESTSUM) -- ${GOTEST_OPTS} ./...); \
		fi \
	done
	$(MAKE) ta-integration-test

# Regenerate the conformance goldens from raw Prometheus (promtool).
# Run this after adding/changing fixtures or bumping the prometheus dependency.
.PHONY: ta-conformance-regen
ta-conformance-regen: promtool
	PROMTOOL=$(PROMTOOL) go test -count=1 ./cmd/otel-allocator/internal/conformance/... -update

# Run only the in-process target allocator + prometheus receiver integration tests.
# They live in a separate Go module so the collector/receiver dependency graph stays
# out of the target allocator binary, but they are in-process (no cluster/network) and
# `make test` runs them too; this target is for iterating on them in isolation.
.PHONY: ta-integration-test
ta-integration-test: gotestsum
	cd cmd/otel-allocator/integrationtest && $(GOTESTSUM) -- ${GOTEST_OPTS} ${GOTEST_COVER_INTEGRATION_OPTS} ./...

# Run precommit checks (format, vet, lint, test, validation)
.PHONY: precommit
precommit: fmt vet lint test ensure-update-is-noop chlog-check

# Check that the branch adds a changelog entry when it changes code.
# Skip with: CHLOG=skip make precommit
.PHONY: chlog-check
chlog-check:
	@./hack/check-changelog-entry.sh

##@ Lint and Format
# Run formatters in every Go module in the repository
.PHONY: fmt
fmt: golangci-lint
	@set -e; for dir in $(GO_MODULE_DIRS); do \
		echo "Running fmt in $$dir"; \
		(cd $$dir && $(GOLANGCI_LINT) run --fix); \
	done

# Run go vet in every Go module in the repository
.PHONY: vet
vet:
	@set -e; for dir in $(GO_MODULE_DIRS); do \
		echo "Running vet in $$dir"; \
		(cd $$dir && go vet ./...); \
	done

# Run go lint in every Go module in the repository
.PHONY: lint
lint: golangci-lint
	@set -e; for dir in $(GO_MODULE_DIRS); do \
		echo "Running lint in $$dir"; \
		(cd $$dir && $(GOLANGCI_LINT) run); \
	done

# Run go mod tidy in every Go module in the repository
.PHONY: tidy
tidy:
	@set -e; for dir in $(GO_MODULE_DIRS); do \
		echo "go mod tidy: $$dir"; \
		(cd $$dir && go mod tidy); \
	done

# Download the dependencies of every Go module in the repository
.PHONY: mod-download
mod-download:
	@set -e; for dir in $(GO_MODULE_DIRS); do \
		echo "go mod download: $$dir"; \
		(cd $$dir && go mod download); \
	done

# Generate code
# apis/ is a nested Go module; pass it explicitly so DeepCopy methods are regenerated
# for the API types (the "./..." pattern does not descend into nested modules).
.PHONY: generate
generate: controller-gen
	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt" paths="./..." paths="./apis/..."

##@ E2E
# end-to-tests
.PHONY: e2e
e2e: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e --report-name e2e

# End-to-end tests for sidecar functionality
.PHONY: e2e-sidecar
e2e-sidecar: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e-sidecar --report-name e2e-sidecar $(CHAINSAW_SELECTOR)

# End-to-end tests for ClusterObservability. The CRD is not bundled, so install
# it directly from config/crd/bases/. --parallel 1 because only the oldest
# active ClusterObservability CR reconciles.
.PHONY: e2e-clusterobservability
e2e-clusterobservability: chainsaw
	kubectl apply -f config/crd/bases/opentelemetry.io_clusterobservabilities.yaml
	$(CHAINSAW) test --test-dir ./tests/e2e-clusterobservability --report-name e2e-clusterobservability --parallel 1

# end-to-end-test for testing automatic RBAC creation
.PHONY: e2e-automatic-rbac
e2e-automatic-rbac: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e-automatic-rbac --report-name e2e-automatic-rbac

# end-to-end-test for testing autoscale
.PHONY: e2e-autoscale
e2e-autoscale: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e-autoscale --report-name e2e-autoscale

# instrumentation end-to-tests, alias to make matrix tests more convenient
# the tests are the same, but the setup is different
.PHONY: e2e-instrumentation-default
e2e-instrumentation-default: e2e-instrumentation

# instrumentation end-to-tests
.PHONY: e2e-instrumentation
e2e-instrumentation: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e-instrumentation --report-name e2e-instrumentation

# no-crds end-to-tests
.PHONY: e2e-no-crds
e2e-no-crds: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e-no-crds --report-name e2e-no-crds

# Log operator pod information for debugging
.PHONY: e2e-log-operator
e2e-log-operator:
	# `-` prefix: a not-yet-started container has no logs, but that must not stop the
	# describe/events below, which are exactly what explains why it has not started
	# (e.g. an operator pod stuck in ContainerCreating during a deploy rollout timeout).
	-kubectl get pod -n opentelemetry-operator-system | grep "opentelemetry-operator" | awk '{print $$1}' | xargs -I {} kubectl logs -n opentelemetry-operator-system {} manager
	kubectl describe pod -n opentelemetry-operator-system -l app.kubernetes.io/name=opentelemetry-operator
	kubectl get events -n opentelemetry-operator-system --sort-by=.lastTimestamp
	kubectl get deploy -A

# Fail if two chainsaw tests share a metadata.name (chainsaw renames collisions
# to <name>#NN, which can't be traced back to a directory in JUnit/Codecov reports).
.PHONY: check-chainsaw-test-names
check-chainsaw-test-names:
	./hack/check-chainsaw-test-names.sh

.PHONY: check-autoinstrumentation-revision
check-autoinstrumentation-revision:
	go run ./hack/autoinstrumentation-revision check

.PHONY: bump-autoinstrumentation-revision
bump-autoinstrumentation-revision:
	go run ./hack/autoinstrumentation-revision apply

# Write the list of collector components the operator has specific support for,
# taken from the parsers in internal/components. Enforced by ensure-update-is-noop.
.PHONY: component-docs
component-docs:
	go run ./hack/gen-component-docs

# Pin the auto-instrumentation image on every Instrumentation CR example to the
# canonical <sdk-version>-<revision> reference. Enforced by ensure-update-is-noop.
.PHONY: update-example-images
update-example-images:
	go run ./hack/update-example-images

# multi-instrumentation end-to-tests, alias to make matrix tests more convenient
# the tests are the same, but the setup is different
.PHONY: e2e-multi-instrumentation-default
e2e-multi-instrumentation-default: e2e-multi-instrumentation

# end-to-tests for multi-instrumentation
.PHONY: e2e-multi-instrumentation
e2e-multi-instrumentation: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e-multi-instrumentation --report-name e2e-multi-instrumentation

# OpAMPBridge CR end-to-tests
.PHONY: e2e-opampbridge
e2e-opampbridge: chainsaw
	OPERATOROPAMPBRIDGE_IMG=$(OPERATOROPAMPBRIDGE_IMG) $(CHAINSAW) test --test-dir ./tests/e2e-opampbridge --report-name e2e-opampbridge

# end-to-end-test for testing pdb support
.PHONY: e2e-pdb
e2e-pdb: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e-pdb --report-name e2e-pdb

# end-to-end-test for PrometheusCR E2E tests
.PHONY: e2e-prometheuscr
e2e-prometheuscr: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e-prometheuscr --report-name e2e-prometheuscr $(CHAINSAW_SELECTOR)

# Target allocator end-to-tests
.PHONY: e2e-targetallocator
e2e-targetallocator: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e-targetallocator --report-name e2e-targetallocator

# Target allocator CR end-to-tests
.PHONY: e2e-targetallocator-cr
e2e-targetallocator-cr: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e-targetallocator-cr --report-name e2e-targetallocator-cr

# Add cert-manager permissions for mTLS testing
.PHONY: add-certmanager-permissions
add-certmanager-permissions: 
	# Kustomize only allows patches in the folder where the kustomization is located
	# This folder is ignored by .gitignore
	cp -r tests/e2e-ta-collector-mtls/certmanager-permissions config/rbac/certmanager-permissions
	cd config/rbac && $(KUSTOMIZE) edit add patch --kind ClusterRole --name manager-role --path certmanager-permissions/certmanager.yaml

# Target allocator collector mTLS end-to-tests
.PHONY: e2e-ta-collector-mtls
e2e-ta-collector-mtls: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e-ta-collector-mtls --report-name e2e-ta-collector-mtls

# end-to-end-test for Annotations/Labels Filters
.PHONY: e2e-metadata-filters
e2e-metadata-filters: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e-metadata-filters --report-name e2e-metadata-filters

# end-to-end-test for testing upgrading
#
# The tests in this group are run sequentially, as two ordered invocations, because
# both manipulate the operator's lifecycle and must not run concurrently:
#   1. upgrade-test boots on operator v0.86.0 (applied above) and its step-01 upgrades
#      to the current build via `make deploy`.
#   2. instrumentation-blocked-upgrade patches the operator's default-image args and
#      restarts it; it requires the current operator, so it must run *after* upgrade-test
#      has swapped it in.
.PHONY: e2e-upgrade
e2e-upgrade: undeploy chainsaw
	kubectl apply -f ./tests/e2e-upgrade/upgrade-test/opentelemetry-operator-v0.86.0.yaml
	go run hack/check-operator-ready.go
	$(CHAINSAW) test --test-dir ./tests/e2e-upgrade/upgrade-test --report-name e2e-upgrade
	$(CHAINSAW) test --test-dir ./tests/e2e-upgrade/instrumentation-blocked-upgrade --report-name e2e-instrumentation-blocked-upgrade

# end-to-end tests to test crd validations
.PHONY: e2e-crd-validations
e2e-crd-validations: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e-crd-validations

# Standalone Target Allocator end-to-end tests
.PHONY: prepare-e2e-ta-standalone
prepare-e2e-ta-standalone: kind kustomize gotestsum
	$(MAKE) start-kind KUBE_VERSION=$(KUBE_VERSION)
	$(MAKE) load-image-all install-targetallocator-prometheus-crds
	@mkdir -p ./.testresults/e2e

.PHONY: e2e-ta-standalone
e2e-ta-standalone: kustomize gotestsum
# Tests deploy TA and collector directly (not via the operator), so image refs are passed as env vars.
	TARGETALLOCATOR_IMG=$(TARGETALLOCATOR_IMG) \
	COLLECTOR_IMG=$(COLLECTOR_IMG) \
	KUSTOMIZE=$(KUSTOMIZE) \
	$(GOTESTSUM) --junitfile ./.testresults/e2e/e2e-ta-standalone.xml -- -tags e2e -count=1 -timeout 10m ./tests/e2e-ta-standalone/...

# End to end metrics collection test comparing against prometheus-operator.
# Deploys via the operator, so run `make prepare-e2e` first.
.PHONY: e2e-collector-metrics
e2e-collector-metrics: gotestsum
	@mkdir -p ./.testresults/e2e
	$(GOTESTSUM) --junitfile ./.testresults/e2e/e2e-collector-metrics.xml -- -tags e2e -count=1 -timeout 15m ./tests/e2e-collector-metrics/...

# Go-based auto-instrumentation e2e tests: the operator injects language agents into
# sample apps, and the tests assert on the telemetry an in-cluster OTLP sink actually
# receives. Deploys via the operator, so run `make prepare-e2e` first. The tests run
# in parallel, each in its own namespace. e2e-instrumentation-go sets the agent images
# built from autoinstrumentation/ in the Instrumentation CRs; e2e-instrumentation-go-default
# leaves them unset, so the operator's default images are used.
.PHONY: e2e-instrumentation-go e2e-instrumentation-go-default
e2e-instrumentation-go e2e-instrumentation-injector-go: E2E_INSTRUMENTATION_IMAGES = \
	INSTRUMENTATION_JAVA_IMG=$(INSTRUMENTATION_JAVA_IMG) \
	INSTRUMENTATION_NODEJS_IMG=$(INSTRUMENTATION_NODEJS_IMG) \
	INSTRUMENTATION_PYTHON_IMG=$(INSTRUMENTATION_PYTHON_IMG) \
	INSTRUMENTATION_DOTNET_IMG=$(INSTRUMENTATION_DOTNET_IMG) \
	INSTRUMENTATION_APACHE_HTTPD_IMG=$(INSTRUMENTATION_APACHE_HTTPD_IMG)
e2e-instrumentation-go e2e-instrumentation-go-default: gotestsum
	@mkdir -p ./.testresults/e2e
	$(E2E_INSTRUMENTATION_IMAGES) OTLPSINK_IMG=$(OTLPSINK_IMG) $(GOTESTSUM) --junitfile ./.testresults/e2e/$@.xml -- -tags e2e -count=1 -timeout 30m ./tests/e2e-instrumentation-go/...

# Auto-instrumentation activated via the opentelemetry-injector. Both targets require the
# operator to run with the operator.autoinstrumentation.injector feature gate
# (add-instrumentation-injector-params) and the agent images built from autoinstrumentation/.
# e2e-instrumentation-injector asserts the injected pod shape with chainsaw;
# e2e-instrumentation-injector-go asserts the telemetry the instrumented apps send.
.PHONY: e2e-instrumentation-injector
e2e-instrumentation-injector: chainsaw
	$(CHAINSAW) test --test-dir ./tests/e2e-instrumentation-injector --report-name e2e-instrumentation-injector

.PHONY: e2e-instrumentation-injector-go
e2e-instrumentation-injector-go: gotestsum
	@mkdir -p ./.testresults/e2e
	INSTRUMENTATION_INJECTOR=true $(E2E_INSTRUMENTATION_IMAGES) OTLPSINK_IMG=$(OTLPSINK_IMG) $(GOTESTSUM) --junitfile ./.testresults/e2e/$@.xml -- -tags e2e -count=1 -timeout 30m -run TestInjectorInstrumentation ./tests/e2e-instrumentation-go/...

# Prepare environment for e2e tests
.PHONY: prepare-e2e
prepare-e2e: chainsaw set-image-controller add-image-targetallocator add-image-opampbridge start-kind cert-manager install-metrics-server install-gateway-api-crds install-targetallocator-prometheus-crds load-image-all deploy
	@mkdir -p ./.testresults/e2e

.PHONY: prepare-e2e-no-crds
prepare-e2e-no-crds: chainsaw set-image-controller add-image-targetallocator add-image-opampbridge start-kind cert-manager install-metrics-server install-targetallocator-prometheus-crds load-image-all deploy-no-crds
	@mkdir -p ./.testresults/e2e

.PHONY: prepare-e2e-clusterobservability
prepare-e2e-clusterobservability: add-rbac-permissions-to-operator
	@$(MAKE) add-operator-arg OPERATOR_ARG=--feature-gates=+operator.clusterobservability
	@$(MAKE) prepare-e2e

# Run operator-sdk scorecard tests for bundles
.PHONY: scorecard-tests
scorecard-tests: operator-sdk
	$(OPERATOR_SDK) scorecard -w=5m bundle/community || (echo "scorecard test for community bundle failed" && exit 1)
	$(OPERATOR_SDK) scorecard -w=5m bundle/openshift || (echo "scorecard test for openshift bundle failed" && exit 1)

##@ Container
# Build the container image, used only for local dev purposes.
# buildx is used to ensure same results for arm based systems (m1/2 chips)
.PHONY: container
container: GOOS = linux
container: manager
	docker build --load -t ${IMG} .

# Push the container image, used only for local dev purposes
.PHONY: container-push
container-push:
	docker push ${IMG}

# Push target allocator container image
.PHONY: container-target-allocator-push
container-target-allocator-push:
	docker push ${TARGETALLOCATOR_IMG}

# Push operator OpAMP bridge container image
.PHONY: container-operator-opamp-bridge-push
container-operator-opamp-bridge-push:
	docker push ${OPERATOROPAMPBRIDGE_IMG}

# Build target allocator container image
.PHONY: container-target-allocator
container-target-allocator: GOOS = linux
container-target-allocator: targetallocator
	docker build --load -t ${TARGETALLOCATOR_IMG} cmd/otel-allocator

# Build operator OpAMP bridge container image
.PHONY: container-operator-opamp-bridge
container-operator-opamp-bridge: GOOS = linux
container-operator-opamp-bridge: operator-opamp-bridge
	docker build --load -t ${OPERATOROPAMPBRIDGE_IMG} cmd/operator-opamp-bridge

# Build every e2e test app image from tests/test-e2e-apps, tagged as the test
# manifests reference them. The python app is built twice, matching the two
# variants published from main (latest and oldest supported python).
.PHONY: container-test-e2e-apps
container-test-e2e-apps:
	@for app in $(TEST_E2E_APPS); do \
		echo "Building $(TEST_E2E_APPS_IMG_PREFIX)/e2e-test-app-$$app:main"; \
		docker build --load -t $(TEST_E2E_APPS_IMG_PREFIX)/e2e-test-app-$$app:main tests/test-e2e-apps/$$app || exit 1; \
	done
	docker build --load -t $(TEST_E2E_APPS_IMG_PREFIX)/e2e-test-app-python:main-3.10 \
		--build-arg BASE_IMAGE=docker.io/library/python:3.10-alpine tests/test-e2e-apps/python

# Build must-gather container image
.PHONY: container-must-gather
container-must-gather: GOOS = linux
container-must-gather: must-gather
	docker build -f cmd/gather/Dockerfile --load -t ${MUSTGATHER_IMG} .

# Push must-gather container image
.PHONY: container-must-gather-push
container-must-gather-push:
	docker push ${MUSTGATHER_IMG}

# Build Java auto-instrumentation container image
.PHONY: container-instrumentation-java
container-instrumentation-java:
	docker build --load -t ${INSTRUMENTATION_JAVA_IMG} autoinstrumentation/java \
		--build-arg version=${INSTRUMENTATION_JAVA_VERSION}

# Build Node.js auto-instrumentation container image
.PHONY: container-instrumentation-nodejs
container-instrumentation-nodejs:
	docker build --load -t ${INSTRUMENTATION_NODEJS_IMG} autoinstrumentation/nodejs \
		--build-arg version=${INSTRUMENTATION_NODEJS_VERSION}

# Build Python auto-instrumentation container image
.PHONY: container-instrumentation-python
container-instrumentation-python:
	docker build --load -t ${INSTRUMENTATION_PYTHON_IMG} autoinstrumentation/python \
		--build-arg version=${INSTRUMENTATION_PYTHON_VERSION}

# Build .NET auto-instrumentation container image
.PHONY: container-instrumentation-dotnet
container-instrumentation-dotnet:
	docker build --load -t ${INSTRUMENTATION_DOTNET_IMG} autoinstrumentation/dotnet \
		--build-arg version=${INSTRUMENTATION_DOTNET_VERSION} \
		--build-arg injector_version=${INSTRUMENTATION_DOTNET_INJECTOR_VERSION}

# Build Apache HTTPD auto-instrumentation container image
.PHONY: container-instrumentation-apache-httpd
container-instrumentation-apache-httpd:
	docker build --load -t ${INSTRUMENTATION_APACHE_HTTPD_IMG} autoinstrumentation/apache-httpd \
		--build-arg version=${INSTRUMENTATION_APACHE_HTTPD_VERSION}

# Build all auto-instrumentation container images
.PHONY: container-instrumentation-all
container-instrumentation-all: container-instrumentation-java container-instrumentation-nodejs container-instrumentation-python container-instrumentation-dotnet container-instrumentation-apache-httpd

##@ Kind Cluster
# Start kind cluster for local development
.PHONY: start-kind
start-kind: kind
ifeq (true,$(START_KIND_CLUSTER))
	# Tolerate a pre-existing cluster (idempotent local re-runs), but do NOT swallow a
	# genuine creation failure with `|| true`.
	@if $(KIND) get clusters 2>/dev/null | grep -qxF $(KIND_CLUSTER_NAME); then \
		echo "kind cluster $(KIND_CLUSTER_NAME) already exists; skipping create"; \
	else \
		$(KIND) create cluster --name $(KIND_CLUSTER_NAME) --config $(KIND_CONFIG); \
	fi
endif

# Stop kind cluster
.PHONY: stop-kind
stop-kind: kind
ifeq (true,$(START_KIND_CLUSTER))
	$(KIND) delete cluster --name $(KIND_CLUSTER_NAME)
endif

# Install metrics server in the cluster
.PHONY: install-metrics-server
install-metrics-server:
	./hack/install-metrics-server.sh

.PHONY: install-gateway-api-crds
install-gateway-api-crds:
	./hack/install-gateway-api-crds.sh

# This only installs the CRDs Target Allocator supports
.PHONY: install-targetallocator-prometheus-crds
install-targetallocator-prometheus-crds:
	./hack/install-targetallocator-prometheus-crds.sh

# Load all container images into kind cluster
.PHONY: load-image-all
load-image-all:
ifeq ($(IMAGE_ARCHIVE),)
	@make container load-image-operator load-image-target-allocator load-image-operator-opamp-bridge
else
	$(KIND) load --name $(KIND_CLUSTER_NAME) image-archive $(IMAGE_ARCHIVE)
endif


# Load operator image into kind cluster
.PHONY: load-image-operator
load-image-operator: container kind
ifeq (true,$(START_KIND_CLUSTER))
	$(KIND) load --name $(KIND_CLUSTER_NAME) docker-image $(IMG)
else
	$(MAKE) container-push
endif

# Load target allocator image into kind cluster
.PHONY: load-image-target-allocator
load-image-target-allocator: container-target-allocator kind
ifeq (true,$(START_KIND_CLUSTER))
	$(KIND) load --name $(KIND_CLUSTER_NAME) docker-image $(TARGETALLOCATOR_IMG)
else
	$(MAKE) container-target-allocator-push
endif

# Build all e2e test app images and load them into the kind cluster, shadowing the
# published images the test manifests reference. Run this (or let CI run it) after
# changing anything under tests/test-e2e-apps.
.PHONY: load-image-test-e2e-apps
load-image-test-e2e-apps: container-test-e2e-apps kind
	$(KIND) load --name $(KIND_CLUSTER_NAME) docker-image \
		$(foreach app,$(TEST_E2E_APPS),$(TEST_E2E_APPS_IMG_PREFIX)/e2e-test-app-$(app):main) \
		$(TEST_E2E_APPS_IMG_PREFIX)/e2e-test-app-python:main-3.10

# Load operator OpAMP bridge image into kind cluster
.PHONY: load-image-operator-opamp-bridge
load-image-operator-opamp-bridge: container-operator-opamp-bridge kind
	$(KIND) load --name $(KIND_CLUSTER_NAME) docker-image ${OPERATOROPAMPBRIDGE_IMG}

# Load all instrumentation images into kind cluster
.PHONY: load-images-instrumentation
load-images-instrumentation: container-instrumentation-all kind
	$(KIND) load --name $(KIND_CLUSTER_NAME) docker-image ${INSTRUMENTATION_JAVA_IMG}
	$(KIND) load --name $(KIND_CLUSTER_NAME) docker-image ${INSTRUMENTATION_NODEJS_IMG}
	$(KIND) load --name $(KIND_CLUSTER_NAME) docker-image ${INSTRUMENTATION_PYTHON_IMG}
	$(KIND) load --name $(KIND_CLUSTER_NAME) docker-image ${INSTRUMENTATION_DOTNET_IMG}
	$(KIND) load --name $(KIND_CLUSTER_NAME) docker-image ${INSTRUMENTATION_APACHE_HTTPD_IMG}

# Install cert-manager in the cluster
.PHONY: cert-manager
cert-manager: cmctl
	# Consider using cmctl to install the cert-manager once install command is not experimental
	kubectl apply --validate=false -f https://github.com/jetstack/cert-manager/releases/download/v${CERTMANAGER_VERSION}/cert-manager.yaml
	$(CMCTL) check api --wait=5m

##@ Tools
PROJECT_DIR := $(shell dirname $(abspath $(lastword $(MAKEFILE_LIST))))
CMCTL = $(shell pwd)/bin/cmctl
# Download cmctl locally if necessary
.PHONY: cmctl
cmctl:
	@{ \
	set -e ;\
	if (`pwd`/bin/cmctl version --client | grep ${CERTMANAGER_VERSION}) > /dev/null 2>&1 ; then \
		exit 0; \
	fi ;\
	TMP_DIR=$$(mktemp -d) ;\
	curl -fSL --retry 5 --retry-delay 2 --retry-all-errors -o $$TMP_DIR/cmctl.tar.gz https://github.com/jetstack/cert-manager/releases/download/v$(CERTMANAGER_VERSION)/cmctl-`go env GOOS`-`go env GOARCH`.tar.gz ;\
	gzip -t $$TMP_DIR/cmctl.tar.gz || { echo "ERROR: downloaded cmctl archive is corrupt or incomplete" >&2; exit 1; } ;\
	tar xzf $$TMP_DIR/cmctl.tar.gz -C $$TMP_DIR ;\
	[ -d bin ] || mkdir bin ;\
	mv $$TMP_DIR/cmctl $(CMCTL) ;\
	rm -rf $$TMP_DIR ;\
	}

KUSTOMIZE ?= $(LOCALBIN)/kustomize
KIND ?= $(LOCALBIN)/kind
CONTROLLER_GEN ?= $(LOCALBIN)/controller-gen
CHLOGGEN ?= $(LOCALBIN)/chloggen
GOLANGCI_LINT ?= $(LOCALBIN)/golangci-lint
CHAINSAW ?= $(LOCALBIN)/chainsaw
GOTESTSUM ?= $(LOCALBIN)/gotestsum
GOVULNCHECK ?= $(LOCALBIN)/govulncheck
ENVTEST ?= $(LOCALBIN)/setup-envtest

# renovate: datasource=go depName=sigs.k8s.io/kustomize/kustomize/v5
KUSTOMIZE_VERSION ?= v5.8.2
# renovate: datasource=go depName=sigs.k8s.io/controller-tools/cmd/controller-gen
CONTROLLER_TOOLS_VERSION ?= v0.23.0
# renovate: datasource=github-releases depName=golangci/golangci-lint
GOLANGCI_LINT_VERSION ?= v2.15.0
# renovate: datasource=go depName=sigs.k8s.io/kind
KIND_VERSION ?= v0.33.0
# renovate: datasource=go depName=github.com/kyverno/chainsaw
CHAINSAW_VERSION ?= v0.2.15
# renovate: datasource=go depName=gotest.tools/gotestsum
GOTESTSUM_VERSION ?= v1.13.0
# renovate: datasource=go depName=golang.org/x/vuln/cmd/govulncheck
GOVULNCHECK_VERSION ?= v1.10.0
# renovate: datasource=go depName=sigs.k8s.io/controller-runtime/tools/setup-envtest
ENVTEST_VERSION ?= v0.25.3
PROMTOOL ?= $(LOCALBIN)/promtool
# promtool is the golden source for the target-allocator conformance suite. It must match
# the prometheus/prometheus library the operator links against, so derive the release version
# straight from go.mod. The library is tagged v0.<major><minor>.<patch> (e.g. v0.312.0 ==
# Prometheus 3.12.0), hence the awk arithmetic below.
PROMTOOL_VERSION ?= $(shell awk '$$1=="github.com/prometheus/prometheus"{split($$2,v,".");printf "%d.%d.%d",int(v[2]/100),v[2]%100,v[3]}' go.mod)

# Install all development tools
.PHONY: install-tools
install-tools: kustomize golangci-lint kind controller-gen crdoc operator-sdk chainsaw gotestsum cmctl govulncheck

# Download kustomize locally if necessary
.PHONY: kustomize
kustomize: ## Download kustomize locally if necessary.
	$(call go-install-tool,$(KUSTOMIZE),sigs.k8s.io/kustomize/kustomize/v5,$(KUSTOMIZE_VERSION))

# Download golangci-lint locally if necessary. Use the release binary rather than go install:
# gci formats with the go/printer of the Go version that built golangci-lint, and it must match
# the Go version gofumpt is based on. See golangci/golangci-lint#6814.
# A binary built by go install reports a "mod sum" in its version output and is replaced.
.PHONY: golangci-lint
golangci-lint: ## Download golangci-lint locally if necessary.
	@{ \
	set -e ;\
	if [ "$$($(GOLANGCI_LINT) version --short 2>/dev/null)" = "$(GOLANGCI_LINT_VERSION:v%=%)" ] && \
		! $(GOLANGCI_LINT) version 2>&1 | grep -q 'mod sum' ; then \
		exit 0; \
	fi ;\
	TMP_DIR=$$(mktemp -d) ;\
	NAME=golangci-lint-$(GOLANGCI_LINT_VERSION:v%=%)-`go env GOOS`-`go env GOARCH` ;\
	curl -fSL --retry 5 --retry-delay 2 --retry-all-errors -o $$TMP_DIR/golangci-lint.tar.gz https://github.com/golangci/golangci-lint/releases/download/$(GOLANGCI_LINT_VERSION)/$$NAME.tar.gz ;\
	gzip -t $$TMP_DIR/golangci-lint.tar.gz || { echo "ERROR: downloaded golangci-lint archive is corrupt or incomplete" >&2; exit 1; } ;\
	tar xzf $$TMP_DIR/golangci-lint.tar.gz -C $$TMP_DIR --strip-components=1 $$NAME/golangci-lint ;\
	[ -d $(LOCALBIN) ] || mkdir -p $(LOCALBIN) ;\
	mv $$TMP_DIR/golangci-lint $(GOLANGCI_LINT) ;\
	rm -rf $$TMP_DIR ;\
	}

# Download kind locally if necessary
.PHONY: kind
kind: ## Download kind locally if necessary.
	$(call go-install-tool,$(KIND),sigs.k8s.io/kind,$(KIND_VERSION))

# Download controller-gen locally if necessary
.PHONY: controller-gen
controller-gen: ## Download controller-gen locally if necessary.
	$(call go-install-tool,$(CONTROLLER_GEN),sigs.k8s.io/controller-tools/cmd/controller-gen,$(CONTROLLER_TOOLS_VERSION))

CRDOC = $(shell pwd)/bin/crdoc
# Download crdoc locally if necessary
.PHONY: crdoc
crdoc: ## Download crdoc locally if necessary.
	$(call go-install-tool,$(CRDOC),fybrik.io/crdoc,v0.5.2)

# Find or download chainsaw
.PHONY: chainsaw
chainsaw: ## Find or download chainsaw
	$(call go-install-tool,$(CHAINSAW),github.com/kyverno/chainsaw,$(CHAINSAW_VERSION))

# Find or download gotestsum
.PHONY: gotestsum
gotestsum: ## Find or download gotestsum
	$(call go-install-tool,$(GOTESTSUM),gotest.tools/gotestsum,$(GOTESTSUM_VERSION))

# Download govulncheck locally if necessary
.PHONY: govulncheck
govulncheck: ## Download govulncheck locally if necessary.
	$(call go-install-tool,$(GOVULNCHECK),golang.org/x/vuln/cmd/govulncheck,$(GOVULNCHECK_VERSION))

# Download setup-envtest locally if necessary
.PHONY: envtest
envtest: ## Download setup-envtest locally if necessary.
	$(call go-install-tool,$(ENVTEST),sigs.k8s.io/controller-runtime/tools/setup-envtest,$(ENVTEST_VERSION))

# testenv.Start looks for the binaries in setup-envtest's default directory and uses the latest
# patch release in the index, so `!` makes setup-envtest pick that release too.
.PHONY: setup-envtest
setup-envtest: envtest ## Download the envtest binaries for KUBE_VERSION.
	$(ENVTEST) use '$(KUBE_VERSION)!'

# Download promtool locally if necessary (conformance suite golden source; can't be go-installed
# because prometheus/prometheus uses replace directives, so pull the release binary).
.PHONY: promtool
promtool: ## Download promtool locally if necessary.
	@{ \
	set -e ;\
	if ($(PROMTOOL) --version 2>&1 | grep $(PROMTOOL_VERSION)) > /dev/null 2>&1 ; then \
		exit 0; \
	fi ;\
	TMP_DIR=$$(mktemp -d) ;\
	curl -fSL --retry 5 --retry-delay 2 --retry-all-errors -o $$TMP_DIR/prometheus.tar.gz https://github.com/prometheus/prometheus/releases/download/v$(PROMTOOL_VERSION)/prometheus-$(PROMTOOL_VERSION).`go env GOOS`-`go env GOARCH`.tar.gz ;\
	gzip -t $$TMP_DIR/prometheus.tar.gz || { echo "ERROR: downloaded prometheus archive is corrupt or incomplete" >&2; exit 1; } ;\
	tar xzf $$TMP_DIR/prometheus.tar.gz -C $$TMP_DIR --strip-components=1 --wildcards '*/promtool' ;\
	[ -d $(LOCALBIN) ] || mkdir -p $(LOCALBIN) ;\
	mv $$TMP_DIR/promtool $(PROMTOOL) ;\
	rm -rf $$TMP_DIR ;\
	}

# Run govulncheck with the project's CVE exception list
.PHONY: govulncheck-run
govulncheck-run: govulncheck ## Run govulncheck, applying excepted CVEs from hack/govulncheck.sh.
	GOVULNCHECK=$(GOVULNCHECK) ./hack/govulncheck.sh

# go-install-tool will 'go install' any package $2 and install it to $1.
PROJECT_DIR := $(shell dirname $(abspath $(lastword $(MAKEFILE_LIST))))
define go-install-tool
@set -e ; \
BIN="$(1)"; PKG="$(2)"; VER="$(3)"; \
DIR="$$(dirname "$$BIN")"; mkdir -p "$$DIR"; \
if [ -x "$$BIN" ] && [ "$$VER" != "latest" ] && echo "$$VER" | grep -q '^v'; then \
  CUR=$$(go version -m "$$BIN" 2>/dev/null | awk '$$1=="mod"{print $$3; exit}'); \
  if [ "$$CUR" = "$$VER" ]; then \
    exit 0; \
  fi; \
  echo "Current version of $$PKG is $$CUR, expected $$VER. Reinstalling..."; \
fi; \
echo "Installing $$PKG@$$VER -> $$BIN"; \
GOBIN="$$DIR" go install "$$PKG@$$VER"
endef

OPERATOR_SDK = $(shell pwd)/bin/operator-sdk
# Download operator-sdk locally if necessary
.PHONY: operator-sdk
operator-sdk: $(LOCALBIN)
	@{ \
	set -e ;\
	if (`pwd`/bin/operator-sdk version | grep ${OPERATOR_SDK_VERSION}) > /dev/null 2>&1 ; then \
		exit 0; \
	fi ;\
	[ -d bin ] || mkdir bin ;\
	curl -L -o $(OPERATOR_SDK) https://github.com/operator-framework/operator-sdk/releases/download/v${OPERATOR_SDK_VERSION}/operator-sdk_`go env GOOS`_`go env GOARCH`;\
	chmod +x $(OPERATOR_SDK) ;\
	}

##@ Bundle
# Generate bundle manifests and metadata, then validate generated files.
.PHONY: generate-bundle
generate-bundle: kustomize operator-sdk manifests set-image-controller api-docs
	@$(SED_INPLACE) 's/minKubeVersion: .*/minKubeVersion: $(MIN_KUBERNETES_VERSION)/' config/manifests/$(BUNDLE_VARIANT)/bases/opentelemetry-operator.clusterserviceversion.yaml

	$(OPERATOR_SDK) generate kustomize manifests -q --input-dir $(MANIFESTS_DIR) --output-dir $(MANIFESTS_DIR)
	cd $(BUNDLE_DIR) && cp ../../PROJECT . && $(KUSTOMIZE) build ../../$(MANIFESTS_DIR) | $(OPERATOR_SDK) generate bundle $(BUNDLE_BUILD_GEN_FLAGS) && rm PROJECT

	# Workaround for https://github.com/operator-framework/operator-sdk/issues/4992
	echo "" >> bundle/$(BUNDLE_VARIANT)/bundle.Dockerfile
	echo "LABEL com.redhat.openshift.versions=v$(MIN_OPENSHIFT_VERSION)" >> bundle/$(BUNDLE_VARIANT)/bundle.Dockerfile
	echo "" >> bundle/$(BUNDLE_VARIANT)/metadata/annotations.yaml
	echo "  com.redhat.openshift.versions: v$(MIN_OPENSHIFT_VERSION)" >> bundle/$(BUNDLE_VARIANT)/metadata/annotations.yaml

	$(OPERATOR_SDK) bundle validate $(BUNDLE_DIR)
	./hack/ignore-createdAt-bundle.sh

# Generate bundle for both community and openshift variants
.PHONY: bundle
bundle:
	BUNDLE_VARIANT=community VERSION=$(VERSION) $(MAKE) generate-bundle
	BUNDLE_VARIANT=openshift VERSION=$(VERSION) $(MAKE) generate-bundle


# Reset bundle configuration to defaults
.PHONY: reset
reset: kustomize operator-sdk manifests
	$(MAKE) VERSION=${OPERATOR_VERSION} set-image-controller
	$(MAKE) set-related-images
	$(OPERATOR_SDK)  generate kustomize manifests -q --input-dir config/manifests/community --output-dir config/manifests/community
	$(OPERATOR_SDK)  generate kustomize manifests -q --input-dir config/manifests/openshift --output-dir config/manifests/openshift

	$(KUSTOMIZE) build config/manifests/community | $(OPERATOR_SDK) generate bundle $(BUNDLE_GEN_FLAGS) --kustomize-dir config/manifests/community --output-dir bundle/community
	$(KUSTOMIZE) build config/manifests/openshift |$(OPERATOR_SDK) generate bundle $(BUNDLE_GEN_FLAGS) --kustomize-dir config/manifests/openshift --output-dir bundle/openshift

	# Workaround for https://github.com/operator-framework/operator-sdk/issues/4992
	echo "" >> bundle/community/metadata/annotations.yaml
	echo "  com.redhat.openshift.versions: v$(MIN_OPENSHIFT_VERSION)" >> bundle/community/metadata/annotations.yaml
	echo "" >> bundle/openshift/metadata/annotations.yaml
	echo "  com.redhat.openshift.versions: v$(MIN_OPENSHIFT_VERSION)" >> bundle/openshift/metadata/annotations.yaml

	$(OPERATOR_SDK) bundle validate ./bundle/community
	$(OPERATOR_SDK) bundle validate ./bundle/openshift
	rm bundle.Dockerfile
	git checkout config/manager/kustomization.yaml config/overlays/openshift/kustomization.yaml
	./hack/ignore-createdAt-bundle.sh

# Build the bundle image, used only for local dev purposes
.PHONY: bundle-build
bundle-build:
	docker build --load -f ./bundle/$(BUNDLE_VARIANT)/bundle.Dockerfile -t $(BUNDLE_IMG) ./bundle/$(BUNDLE_VARIANT)

# Push bundle image to registry
.PHONY: bundle-push
bundle-push:
	docker push $(BUNDLE_IMG)

##@ Documentation
# Generate API documentation from CRDs
.PHONY: api-docs
api-docs: crdoc kustomize
	@{ \
	set -e ;\
	TMP_MANIFEST_DIR=$$(mktemp -d) ; \
	cp -r config/crd/* $$TMP_MANIFEST_DIR; \
	$(MAKE) CRD_OPTIONS=$(CRD_OPTIONS),maxDescLen=1200 MANIFEST_DIR=$$TMP_MANIFEST_DIR/bases manifests ;\
	TMP_DIR=$$(mktemp -d) ; \
	$(KUSTOMIZE) build $$TMP_MANIFEST_DIR -o $$TMP_DIR ;\
	mkdir -p docs/api ;\
	for crdmanifest in $$TMP_DIR/*; do \
	  filename="$$(basename -s .opentelemetry.io.yaml $$crdmanifest)" ;\
	  filename="$${filename#apiextensions.k8s.io_v1_customresourcedefinition_}" ;\
	  if [ "$$filename" = "clusterobservabilities" ]; then \
	    echo "Skipping API documentation generation for clusterobservabilities (internal alpha API)" ;\
	  else \
	    $(CRDOC) --resources $$crdmanifest --output docs/api/$$filename.md ;\
	  fi ;\
	done;\
	}

##@ Changelog
# Install chloggen tool
.PHONY: chlog-install
chlog-install: $(CHLOGGEN)
$(CHLOGGEN): $(LOCALBIN)
	GOBIN=$(LOCALBIN) go install go.opentelemetry.io/build-tools/chloggen@v0.23.1

FILENAME?=$(shell git branch --show-current)
# Create new changelog entry
.PHONY: chlog-new
chlog-new: chlog-install
	$(CHLOGGEN) new --filename $(FILENAME)

# Validate changelog entries
.PHONY: chlog-validate
chlog-validate: chlog-install
	$(CHLOGGEN) validate

# Preview changelog update
.PHONY: chlog-preview
chlog-preview: chlog-install
	$(CHLOGGEN) update --dry

# Update changelog for release
.PHONY: chlog-update
chlog-update: chlog-install chlog-insert-components
	$(CHLOGGEN) update --version $(VERSION)

# Insert component versions into changelog
.PHONY: chlog-insert-components
chlog-insert-components:
	@echo "### Components" > components.md
	@echo "" >>components.md
	@echo "* [OpenTelemetry Collector - v${OTELCOL_VERSION}](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v${OTELCOL_VERSION})" >>components.md
	@echo "* [OpenTelemetry Contrib - v${OTELCOL_VERSION}](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v${OTELCOL_VERSION})" >>components.md
	@echo "* [Java auto-instrumentation - v${DEFAULT_INSTRUMENTATION_JAVA_VERSION}-${INSTRUMENTATION_JAVA_REVISION}](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v${DEFAULT_INSTRUMENTATION_JAVA_VERSION})" >>components.md
	@echo "* [.NET auto-instrumentation - v${DEFAULT_INSTRUMENTATION_DOTNET_VERSION}-${INSTRUMENTATION_DOTNET_REVISION}](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v${DEFAULT_INSTRUMENTATION_DOTNET_VERSION})" >>components.md
	@echo "* [Node.JS - v${INSTRUMENTATION_NODEJS_VERSION}-${INSTRUMENTATION_NODEJS_REVISION}](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v${INSTRUMENTATION_NODEJS_VERSION})" >>components.md
	@echo "* [Python - v${DEFAULT_INSTRUMENTATION_PYTHON_VERSION}-${INSTRUMENTATION_PYTHON_REVISION}](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v${DEFAULT_INSTRUMENTATION_PYTHON_VERSION})" >>components.md
	@echo "* [Ruby - v${DEFAULT_INSTRUMENTATION_RUBY_VERSION}](https://github.com/open-telemetry/opentelemetry-ruby-instrumentation/releases/tag/v${DEFAULT_INSTRUMENTATION_RUBY_VERSION})" >>components.md
	@echo "* [Go - ${DEFAULT_INSTRUMENTATION_GO_VERSION}](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/${DEFAULT_INSTRUMENTATION_GO_VERSION})" >>components.md
	@echo "* [PHP - ${DEFAULT_INSTRUMENTATION_PHP_VERSION}](https://packagist.org/packages/open-telemetry/ext-opentelemetry/#${DEFAULT_INSTRUMENTATION_PHP_VERSION})" >>components.md
	@echo "* [ApacheHTTPD - ${DEFAULT_INSTRUMENTATION_APACHE_HTTPD_VERSION}-${INSTRUMENTATION_APACHE_HTTPD_REVISION}](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv${DEFAULT_INSTRUMENTATION_APACHE_HTTPD_VERSION})" >>components.md
	@echo "* [Nginx - ${DEFAULT_INSTRUMENTATION_NGINX_VERSION}-${INSTRUMENTATION_APACHE_HTTPD_REVISION}](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv${DEFAULT_INSTRUMENTATION_NGINX_VERSION})" >>components.md
	@$(SED_INPLACE) '/<!-- next version -->/r ./components.md' CHANGELOG.md
	@$(SED_INPLACE) '/<!-- next version -->/G' CHANGELOG.md
	@rm components.md

##@ Catalog
# Download opm locally if necessary
.PHONY: opm
OPM = ./bin/opm
opm: ## Download opm locally if necessary.
ifeq (,$(wildcard $(OPM)))
ifeq (,$(shell which opm 2>/dev/null))
	@{ \
	set -e ;\
	mkdir -p $(dir $(OPM)) ;\
	OS=$(shell go env GOOS) && ARCH=$(shell go env GOARCH) && \
	curl -sSLo $(OPM) https://github.com/operator-framework/operator-registry/releases/download/v1.28.0/${OS}-${ARCH}-opm ;\
	chmod +x $(OPM) ;\
	}
else
OPM = $(shell which opm)
endif
endif

# A comma-separated list of bundle images (e.g. make catalog-build BUNDLE_IMGS=example.com/operator-bundle:v0.1.0,example.com/operator-bundle:v0.2.0).
# These images MUST exist in a registry and be pull-able.
BUNDLE_IMGS ?= $(BUNDLE_IMG)

# The image tag given to the resulting catalog image (e.g. make catalog-build CATALOG_IMG=example.com/operator-catalog:v0.2.0).
CATALOG_IMG ?= ${IMG_PREFIX}/${IMG_REPO}-catalog:${VERSION}

# Set CATALOG_BASE_IMG to an existing catalog image tag to add $BUNDLE_IMGS to that image.
ifneq ($(origin CATALOG_BASE_IMG), undefined)
FROM_INDEX_OPT := --from-index $(CATALOG_BASE_IMG)
endif

# Build a catalog image by adding bundle images to an empty catalog using the operator package manager tool, 'opm'.
## This recipe invokes 'opm' in 'semver' bundle add mode. For more information on add modes, see:
## https://github.com/operator-framework/community-operators/blob/7f1438c/docs/packaging-operator.md#updating-your-existing-operator
.PHONY: catalog-build
catalog-build: opm bundle-build bundle-push ## Build a catalog image.
	$(OPM) index add --container-tool docker --mode semver --tag $(CATALOG_IMG) --bundles $(BUNDLE_IMGS) $(FROM_INDEX_OPT)

# Push the catalog image.
.PHONY: catalog-push
catalog-push: ## Push a catalog image.
	docker push $(CATALOG_IMG)

##@ Supply Chain Security

# Tool versions for supply chain securitya
# renovate: datasource=github-releases depName=sigstore/cosign
COSIGN_VERSION ?= v2.6.6
COSIGN ?= $(LOCALBIN)/cosign
UPLOAD ?= true


# Download cosign locally if necessary
.PHONY: cosign
cosign: $(LOCALBIN)
	@{ \
	set -e ;\
	if [ -x "$(COSIGN)" ] && "$(COSIGN)" version 2>/dev/null | grep -q "$(COSIGN_VERSION)"; then exit 0; fi ;\
	OS=$(shell go env GOOS) && ARCH=$(shell go env GOARCH) ;\
	curl -sSfL "https://github.com/sigstore/cosign/releases/download/$(COSIGN_VERSION)/cosign-$${OS}-$${ARCH}" -o "$(COSIGN)" ;\
	chmod +x "$(COSIGN)" ;\
	}

# Sign container images with keyless cosign.
# Usage: make cosign-sign IMAGE=ghcr.io/... DIGEST=sha256:...
# Both IMAGE and DIGEST must be set.
.PHONY: cosign-sign
cosign-sign: cosign
ifndef IMAGE
	$(error IMAGE is not set. Usage: make cosign-sign IMAGE=<image> DIGEST=<digest>)
endif
ifndef DIGEST
	$(error DIGEST is not set. Usage: make cosign-sign IMAGE=<image> DIGEST=<digest>)
endif
	$(COSIGN) sign --yes --upload=$(UPLOAD) "$(IMAGE)@$(DIGEST)"

##@ Release

.PHONY: create-release-issue
create-release-issue: ## Create a GitHub issue for the next release (use DRY_RUN=true to preview)
ifeq ($(DRY_RUN),true)
	hack/create-release-issue.sh $(if $(RELEASE_VERSION),--version $(RELEASE_VERSION)) --dry-run
else
	hack/create-release-issue.sh $(if $(RELEASE_VERSION),--version $(RELEASE_VERSION))
endif

# Create container image archive with all images. Set BUILD_TEST_E2E_APPS=true to
# also build the e2e test app images from source and include them, so tests run
# against local changes to tests/test-e2e-apps instead of the published images (CI
# does this whenever those files change).
container-image-archive: IMAGE_LIST_FILE = images-$(VERSION).txt
container-image-archive: container container-target-allocator container-operator-opamp-bridge container-instrumentation-all
ifeq ($(BUILD_TEST_E2E_APPS),true)
container-image-archive: container-test-e2e-apps
endif
ifeq ($(IMAGE_ARCHIVE),)
	$(error "Use make container-image-archive IMAGE_ARCHIVE=<filename>")
endif
	@rm -f $(IMAGE_LIST_FILE)
	@echo "$(IMG)" >>$(IMAGE_LIST_FILE)
	@echo "$(TARGETALLOCATOR_IMG)" >>$(IMAGE_LIST_FILE)
	@echo "$(OPERATOROPAMPBRIDGE_IMG)" >>$(IMAGE_LIST_FILE)
	@echo "$(INSTRUMENTATION_JAVA_IMG)" >>$(IMAGE_LIST_FILE)
	@echo "$(INSTRUMENTATION_NODEJS_IMG)" >>$(IMAGE_LIST_FILE)
	@echo "$(INSTRUMENTATION_PYTHON_IMG)" >>$(IMAGE_LIST_FILE)
	@echo "$(INSTRUMENTATION_DOTNET_IMG)" >>$(IMAGE_LIST_FILE)
	@echo "$(INSTRUMENTATION_APACHE_HTTPD_IMG)" >>$(IMAGE_LIST_FILE)
ifeq ($(BUILD_TEST_E2E_APPS),true)
	@for app in $(TEST_E2E_APPS); do \
		echo "$(TEST_E2E_APPS_IMG_PREFIX)/e2e-test-app-$$app:main" >>$(IMAGE_LIST_FILE); \
	done
	@echo "$(TEST_E2E_APPS_IMG_PREFIX)/e2e-test-app-python:main-3.10" >>$(IMAGE_LIST_FILE)
endif
	xargs -x -n 50 docker save -o "$(IMAGE_ARCHIVE)" <$(IMAGE_LIST_FILE)

##@ Validation
# Check markdown files for broken links using lychee
.PHONY: markdown-link-check
markdown-link-check:
	@command -v lychee >/dev/null 2>&1 || { \
		echo "Install: cargo install lychee"; \
		exit 1; \
	}
	lychee --config .github/lychee.toml --root-dir "$(CURDIR)" --verbose --no-progress .
