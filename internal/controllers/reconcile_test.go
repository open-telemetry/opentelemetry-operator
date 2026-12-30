// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package controllers_test

import (
	"context"
	"crypto/tls"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	routev1 "github.com/openshift/api/route/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	v1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	policyV1 "k8s.io/api/policy/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/events"
	"k8s.io/utils/ptr"
	controllerruntime "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
	k8sconfig "sigs.k8s.io/controller-runtime/pkg/client/config"
	runtimecluster "sigs.k8s.io/controller-runtime/pkg/cluster"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	ctrlenvtest "sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	k8sreconcile "sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/yaml"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/openshift"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/prometheus"
	autoRBAC "github.com/open-telemetry/opentelemetry-operator/internal/autodetect/rbac"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/targetallocator"
	"github.com/open-telemetry/opentelemetry-operator/internal/components"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/internal/controllers"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests/collector"
	"github.com/open-telemetry/opentelemetry-operator/internal/naming"
	"github.com/open-telemetry/opentelemetry-operator/internal/version"
	"github.com/open-telemetry/opentelemetry-operator/pkg/collector/upgrade"
)

const (
	baseTaImage    = "something:tag"
	updatedTaImage = "another:tag"
	expectHostname = "something-else.com"
	labelName      = "something"
	labelVal       = "great"
	annotationName = "io.opentelemetry/test"
	annotationVal  = "true"
)

var extraPorts = v1beta1.PortsSpec{
	ServicePort: v1.ServicePort{
		Name:       "port-web",
		Protocol:   "TCP",
		Port:       8080,
		TargetPort: intstr.FromInt32(8080),
	},
}

type check[T any] func(t *testing.T, params T)

func TestCollectorServiceDefaults(t *testing.T) {
	col := testCollectorWithMode(t, "service-defaults", v1beta1.ModeDeployment)
	col.Spec.Config.Extensions = &v1beta1.AnyConfig{Object: map[string]any{
		"health_check": map[string]any{"endpoint": "0.0.0.0:13133"},
	}}
	col.Spec.Config.Service.Extensions = []string{"health_check"}
	params := manifests.Params{OtelCol: col, Config: config.New(), Log: logger}

	for _, build := range []func(manifests.Params) (*v1.Service, error){
		collector.Service, collector.HeadlessService, collector.MonitoringService, collector.ExtensionService,
	} {
		desired, err := build(params)
		require.NoError(t, err)
		require.NotNil(t, desired)
		t.Run(desired.Name, func(t *testing.T) {
			reconcile := func() controllerutil.OperationResult {
				t.Helper()
				existing := desired.DeepCopy()
				mutate := manifests.MutateFuncFor(existing, desired)
				result, err := controllerutil.CreateOrUpdate(t.Context(), k8sClient, existing, mutate)
				require.NoError(t, err)
				return result
			}
			require.Equal(t, controllerutil.OperationResultCreated, reconcile())
			t.Cleanup(func() { assert.NoError(t, k8sClient.Delete(ctx, desired)) })
			assert.Equal(t, controllerutil.OperationResultNone, reconcile())

			desired.Spec.Ports[0].Port++
			assert.Equal(t, controllerutil.OperationResultUpdated, reconcile())
			assert.Equal(t, controllerutil.OperationResultNone, reconcile())

			desired.Spec.IPFamilyPolicy = ptr.To(v1.IPFamilyPolicyPreferDualStack)
			assert.Equal(t, controllerutil.OperationResultUpdated, reconcile())
			assert.Equal(t, controllerutil.OperationResultNone, reconcile())
		})
	}
}

func TestOpenTelemetryCollectorReconciler_Reconcile(t *testing.T) {
	addedMetadataDeployment := testCollectorWithMode(t, "test-deployment", v1beta1.ModeDeployment)
	addedMetadataDeployment.Labels = map[string]string{
		labelName: labelVal,
	}
	addedMetadataDeployment.Annotations = map[string]string{
		annotationName: annotationVal,
	}
	deploymentExtraPorts := testCollectorWithModeAndReplicas(t, "test-deployment", v1beta1.ModeDeployment, 3)
	deploymentExtraPorts.Spec.Ports = append(deploymentExtraPorts.Spec.Ports, extraPorts)
	deploymentExtraPorts.Spec.DeploymentUpdateStrategy = appsv1.DeploymentStrategy{
		RollingUpdate: &appsv1.RollingUpdateDeployment{
			MaxUnavailable: &intstr.IntOrString{
				Type:   intstr.Int,
				IntVal: 1,
			},
			MaxSurge: &intstr.IntOrString{
				Type:   intstr.Int,
				IntVal: 1,
			},
		},
	}
	deploymentExtraPorts.Annotations = map[string]string{
		"new-annotation": "new-value",
	}
	baseOTLPParams := testCollectorAssertNoErr(t, "test-otlp", "", otlpTestFile)
	ingressParams := testCollectorAssertNoErr(t, "test-ingress", "", testFileIngress)
	ingressParams.Spec.Ingress.Type = "ingress"
	updatedIngressParams := testCollectorAssertNoErr(t, "test-ingress", "", testFileIngress)
	updatedIngressParams.Spec.Ingress.Type = "ingress"
	updatedIngressParams.Spec.Ingress.Annotations = map[string]string{"blub": "blob"}
	updatedIngressParams.Spec.Ingress.Hostname = expectHostname
	routeParams := testCollectorAssertNoErr(t, "test-route", "", testFileIngress)
	routeParams.Spec.Ingress.Type = v1beta1.IngressTypeRoute
	routeParams.Spec.Ingress.Route.Termination = v1beta1.TLSRouteTerminationTypeInsecure
	updatedRouteParams := testCollectorAssertNoErr(t, "test-route", "", testFileIngress)
	updatedRouteParams.Spec.Ingress.Type = v1beta1.IngressTypeRoute
	updatedRouteParams.Spec.Ingress.Route.Termination = v1beta1.TLSRouteTerminationTypeInsecure
	updatedRouteParams.Spec.Ingress.Hostname = expectHostname
	noneFilterStrategyParams := testCollectorAssertNoErr(t, "test-stateful-ta-none-filter", baseTaImage, promFile)
	noneFilterStrategyParams.Spec.TargetAllocator.FilterStrategy = v1beta1.TargetAllocatorFilterStrategyNone
	deletedParams := testCollectorWithMode(t, "test2", v1beta1.ModeDeployment)
	now := metav1.NewTime(time.Now())
	deletedParams.DeletionTimestamp = &now

	type args struct {
		params v1beta1.OpenTelemetryCollector
		// an optional list of updates to supply after the initial object
		updates []v1beta1.OpenTelemetryCollector
	}
	type want struct {
		// result check
		result controllerruntime.Result
		// a check to run against the current state applied
		checks []check[v1beta1.OpenTelemetryCollector]
		// if an error from creation validation is expected
		validateErr assert.ErrorAssertionFunc
		// if an error from reconciliation is expected
		wantErr assert.ErrorAssertionFunc
	}
	tests := []struct {
		name string
		args args
		want []want
	}{
		{
			name: "deployment collector",
			args: args{
				params:  addedMetadataDeployment,
				updates: []v1beta1.OpenTelemetryCollector{deploymentExtraPorts},
			},
			want: []want{
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							d := appsv1.Deployment{}
							exists, err := populateObjectIfExists(t, &d, namespacedObjectName(naming.Collector(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							assert.Equal(t, int32(2), *d.Spec.Replicas)
							assert.Contains(t, d.Annotations, annotationName)
							assert.Contains(t, d.Labels, labelName)
							// confirm the initial strategy is unset
							assert.Equal(t, d.Spec.Strategy.RollingUpdate.MaxUnavailable.IntVal, int32(0))
							assert.Equal(t, d.Spec.Strategy.RollingUpdate.MaxSurge.IntVal, int32(0))
							svc := &v1.Service{}
							exists, err = populateObjectIfExists(t, svc, namespacedObjectName(naming.Service(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							assert.Equal(t, svc.Spec.Selector, map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.test-deployment",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
							})
							sa := &v1.ServiceAccount{}
							exists, err = populateObjectIfExists(t, sa, namespacedObjectName(naming.ServiceAccount(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							assert.Equal(t, map[string]string{
								annotationName: "true",
							}, sa.Annotations)
							saPatch := sa.DeepCopy()
							saPatch.Annotations["user-defined-annotation"] = "value"
							err = k8sClient.Patch(ctx, saPatch, client.MergeFrom(sa))
							require.NoError(t, err)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							d := appsv1.Deployment{}
							exists, err := populateObjectIfExists(t, &d, namespacedObjectName(naming.Collector(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							assert.Equal(t, int32(3), *d.Spec.Replicas)
							// confirm the strategy has been changed
							assert.Equal(t, d.Spec.Strategy.RollingUpdate.MaxUnavailable.IntVal, int32(1))
							assert.Equal(t, d.Spec.Strategy.RollingUpdate.MaxSurge.IntVal, int32(1))
							// confirm that we don't remove annotations and labels even if we don't set them
							assert.Contains(t, d.Annotations, annotationName)
							assert.Contains(t, d.Labels, labelName)
							actual := v1.Service{}
							exists, err = populateObjectIfExists(t, &actual, namespacedObjectName(naming.Service(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							assert.Contains(t, actual.Spec.Ports, extraPorts.ServicePort)
							assert.Equal(t, actual.Spec.Selector, map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.test-deployment",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
							})

							sa := &v1.ServiceAccount{}
							exists, err = populateObjectIfExists(t, sa, namespacedObjectName(naming.ServiceAccount(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							assert.Equal(t, map[string]string{
								annotationName:            "true",
								"user-defined-annotation": "value",
								"new-annotation":          "new-value",
							}, sa.Annotations)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
			},
		},

		{
			name: "otlp receiver collector",
			args: args{
				params:  baseOTLPParams,
				updates: []v1beta1.OpenTelemetryCollector{},
			},
			want: []want{
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							d := appsv1.StatefulSet{}
							exists, err := populateObjectIfExists(t, &d, namespacedObjectName(naming.Collector(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							assert.Equal(t, int32(1), *d.Spec.Replicas)
							svc := &v1.Service{}
							exists, err = populateObjectIfExists(t, svc, namespacedObjectName(naming.Service(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							assert.Equal(t, svc.Spec.Selector, map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.test-otlp",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
							})
							assert.Len(t, svc.Spec.Ports, 4)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
			},
		},
		{
			name: "invalid mode",
			args: args{
				params:  testCollectorWithMode(t, "test-invalid", "bad"),
				updates: []v1beta1.OpenTelemetryCollector{},
			},
			want: []want{
				{
					result:  controllerruntime.Result{},
					checks:  []check[v1beta1.OpenTelemetryCollector]{},
					wantErr: assert.NoError,
					validateErr: func(t assert.TestingT, err2 error, msgAndArgs ...any) bool {
						return assert.ErrorContains(t, err2, "Unsupported value: \"bad\"", msgAndArgs)
					},
				},
			},
		},
		{
			name: "invalid prometheus configuration",
			args: args{
				params:  testCollectorAssertNoErr(t, "test-invalid-prom", baseTaImage, testFileIngress),
				updates: []v1beta1.OpenTelemetryCollector{},
			},
			want: []want{
				{
					result:  controllerruntime.Result{},
					checks:  []check[v1beta1.OpenTelemetryCollector]{},
					wantErr: assert.NoError,
					validateErr: func(t assert.TestingT, err2 error, msgAndArgs ...any) bool {
						return assert.ErrorContains(t, err2, "no prometheus available as part of the configuration", msgAndArgs)
					},
				},
			},
		},
		{
			name: "deployment collector with ingress",
			args: args{
				params:  ingressParams,
				updates: []v1beta1.OpenTelemetryCollector{updatedIngressParams},
			},
			want: []want{
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							d := networkingv1.Ingress{}
							exists, err := populateObjectIfExists(t, &d, namespacedObjectName(naming.Ingress(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							d := networkingv1.Ingress{}
							exists, err := populateObjectIfExists(t, &d, namespacedObjectName(naming.Ingress(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							assert.Equal(t, "something-else.com", d.Spec.Rules[0].Host)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
			},
		},
		{
			name: "deployment collector with routes",
			args: args{
				params:  routeParams,
				updates: []v1beta1.OpenTelemetryCollector{updatedRouteParams},
			},
			want: []want{
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							got := routev1.Route{}
							nsn := types.NamespacedName{Namespace: params.Namespace, Name: "otlp-grpc-test-route-route"}
							exists, err := populateObjectIfExists(t, &got, nsn)
							assert.NoError(t, err)
							assert.True(t, exists)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							got := routev1.Route{}
							nsn := types.NamespacedName{Namespace: params.Namespace, Name: "otlp-grpc-test-route-route"}
							exists, err := populateObjectIfExists(t, &got, nsn)
							assert.NoError(t, err)
							assert.True(t, exists)
							assert.Equal(t, "otlp-grpc.something-else.com", got.Spec.Host)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
			},
		},
		{
			name: "hpa v2 deployment collector",
			args: args{
				params:  testCollectorWithHPA(t, 3, 5),
				updates: []v1beta1.OpenTelemetryCollector{testCollectorWithHPA(t, 1, 9)},
			},
			want: []want{
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							actual := autoscalingv2.HorizontalPodAutoscaler{}
							exists, hpaErr := populateObjectIfExists(t, &actual, namespacedObjectName(naming.HorizontalPodAutoscaler(params.Name), params.Namespace))
							assert.NoError(t, hpaErr)
							require.Len(t, actual.Spec.Metrics, 1)
							assert.Equal(t, int32(90), *actual.Spec.Metrics[0].Resource.Target.AverageUtilization)
							assert.Equal(t, int32(3), *actual.Spec.MinReplicas)
							assert.Equal(t, int32(5), actual.Spec.MaxReplicas)
							assert.True(t, exists)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							actual := autoscalingv2.HorizontalPodAutoscaler{}
							exists, hpaErr := populateObjectIfExists(t, &actual, namespacedObjectName(naming.HorizontalPodAutoscaler(params.Name), params.Namespace))
							assert.NoError(t, hpaErr)
							require.Len(t, actual.Spec.Metrics, 1)
							assert.Equal(t, int32(90), *actual.Spec.Metrics[0].Resource.Target.AverageUtilization)
							assert.Equal(t, int32(1), *actual.Spec.MinReplicas)
							assert.Equal(t, int32(9), actual.Spec.MaxReplicas)
							assert.True(t, exists)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
			},
		},
		{
			name: "policy v1 deployment collector",
			args: args{
				params:  testCollectorWithModeAndReplicas(t, "policytest", v1beta1.ModeDeployment, 3),
				updates: []v1beta1.OpenTelemetryCollector{testCollectorWithPDB(t, 1, 0)},
			},
			want: []want{
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							actual := policyV1.PodDisruptionBudget{}
							exists, pdbErr := populateObjectIfExists(t, &actual, namespacedObjectName(naming.HorizontalPodAutoscaler(params.Name), params.Namespace))
							assert.NoError(t, pdbErr)
							assert.Equal(t, int32(1), actual.Spec.MaxUnavailable.IntVal)
							assert.Nil(t, actual.Spec.MinAvailable)
							assert.True(t, exists)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							actual := policyV1.PodDisruptionBudget{}
							exists, pdbErr := populateObjectIfExists(t, &actual, namespacedObjectName(naming.HorizontalPodAutoscaler(params.Name), params.Namespace))
							assert.NoError(t, pdbErr)
							assert.Nil(t, actual.Spec.MaxUnavailable)
							assert.Equal(t, int32(1), actual.Spec.MinAvailable.IntVal)
							assert.True(t, exists)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
			},
		},
		{
			name: "daemonset collector",
			args: args{
				params: testCollectorWithMode(t, "test-daemonset", v1beta1.ModeDaemonSet),
			},
			want: []want{
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							exists, err := populateObjectIfExists(t, &appsv1.DaemonSet{}, namespacedObjectName(naming.Collector(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
			},
		},
		{
			name: "stateful should update collector with TA",
			args: args{
				params: testCollectorWithMode(t, "test-stateful-ta", v1beta1.ModeStatefulSet),
				updates: []v1beta1.OpenTelemetryCollector{
					testCollectorAssertNoErr(t, "test-stateful-ta", baseTaImage, promFile),
					testCollectorAssertNoErr(t, "test-stateful-ta", baseTaImage, updatedPromFile),
					testCollectorAssertNoErr(t, "test-stateful-ta", updatedTaImage, updatedPromFile),
				},
			},
			want: []want{
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							configHash, _ := getConfigMapSHAFromString(params.Spec.Config)
							configHash = configHash[:8]
							exists, err := populateObjectIfExists(t, &v1.ConfigMap{}, namespacedObjectName(naming.ConfigMap(params.Name, configHash), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							exists, err = populateObjectIfExists(t, &appsv1.StatefulSet{}, namespacedObjectName(naming.Collector(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							// Check the TA doesn't exist
							exists, err = populateObjectIfExists(t, &v1alpha1.TargetAllocator{}, namespacedObjectName(naming.TargetAllocator(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.False(t, exists)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							configHash, _ := getConfigMapSHAFromString(params.Spec.Config)
							configHash = configHash[:8]
							exists, err := populateObjectIfExists(t, &v1.ConfigMap{}, namespacedObjectName(naming.ConfigMap(params.Name, configHash), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							actual := v1alpha1.TargetAllocator{}
							exists, err = populateObjectIfExists(t, &actual, namespacedObjectName(params.Name, params.Namespace))
							require.NoError(t, err)
							require.True(t, exists)
							relabelConfigFilterStrategy := v1beta1.TargetAllocatorFilterStrategyRelabelConfig
							expected := v1alpha1.TargetAllocator{
								ObjectMeta: metav1.ObjectMeta{
									Name:      params.Name,
									Namespace: params.Namespace,
									Labels: map[string]string{
										"app.kubernetes.io/managed-by": "opentelemetry-operator",
									},
								},
								Spec: v1alpha1.TargetAllocatorSpec{
									OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{},
									AllocationStrategy:        "consistent-hashing",
									FilterStrategy:            &relabelConfigFilterStrategy,
									PrometheusCR: v1beta1.TargetAllocatorPrometheusCR{
										ScrapeInterval:         &metav1.Duration{Duration: time.Second * 30},
										ServiceMonitorSelector: &metav1.LabelSelector{},
										PodMonitorSelector:     &metav1.LabelSelector{},
									},
								},
							}
							assert.Equal(t, expected.Name, actual.Name)
							assert.Equal(t, expected.Namespace, actual.Namespace)
							assert.Equal(t, expected.Labels, actual.Labels)
							assert.Equal(t, baseTaImage, actual.Spec.Image)
							assert.Equal(t, expected.Spec.AllocationStrategy, actual.Spec.AllocationStrategy)
							assert.Equal(t, expected.Spec.FilterStrategy, actual.Spec.FilterStrategy)
							assert.Equal(t, expected.Spec.ScrapeConfigs, actual.Spec.ScrapeConfigs)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							configHash, _ := getConfigMapSHAFromString(params.Spec.Config)
							configHash = configHash[:8]
							exists, err := populateObjectIfExists(t, &v1.ConfigMap{}, namespacedObjectName(naming.ConfigMap(params.Name, configHash), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							actual := v1alpha1.TargetAllocator{}
							exists, err = populateObjectIfExists(t, &actual, namespacedObjectName(params.Name, params.Namespace))
							require.NoError(t, err)
							require.True(t, exists)
							assert.Nil(t, actual.Spec.ScrapeConfigs)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							actual := v1alpha1.TargetAllocator{}
							exists, err := populateObjectIfExists(t, &actual, namespacedObjectName(params.Name, params.Namespace))
							require.NoError(t, err)
							require.True(t, exists)
							assert.Equal(t, actual.Spec.Image, updatedTaImage)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
			},
		},
		{
			name: "stateful collector with target allocator filtering disabled",
			args: args{
				params: noneFilterStrategyParams,
			},
			want: []want{
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							actual := v1alpha1.TargetAllocator{}
							exists, err := populateObjectIfExists(t, &actual, namespacedObjectName(params.Name, params.Namespace))
							require.NoError(t, err)
							require.True(t, exists)
							require.NotNil(t, actual.Spec.FilterStrategy)
							assert.Equal(t, v1beta1.TargetAllocatorFilterStrategyNone, *actual.Spec.FilterStrategy)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
			},
		},
		{
			name: "collector is being deleted",
			args: args{
				params:  deletedParams,
				updates: []v1beta1.OpenTelemetryCollector{},
			},
			want: []want{
				{
					result: controllerruntime.Result{},
					checks: []check[v1beta1.OpenTelemetryCollector]{
						func(t *testing.T, params v1beta1.OpenTelemetryCollector) {
							o := v1beta1.OpenTelemetryCollector{}
							exists, err := populateObjectIfExists(t, &o, namespacedObjectName(naming.Collector(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.False(t, exists) // There should be no collector anymore
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testContext := t.Context()
			nsn := types.NamespacedName{Name: tt.args.params.Name, Namespace: tt.args.params.Namespace}
			testCtx := t.Context()

			cfg := config.Config{
				CollectorImage:                "default-collector",
				TargetAllocatorImage:          "default-ta-allocator",
				OpenShiftRoutesAvailability:   openshift.RoutesAvailable,
				PrometheusCRAvailability:      prometheus.Available,
				TargetAllocatorConfigMapEntry: "remoteconfiguration.yaml",
				CollectorConfigMapEntry:       "collector.yaml",
				EnableInstrumentationCRDs:     true,
			}
			reconciler := createTestReconciler(t, testCtx, cfg)

			assert.True(t, len(tt.want) > 0, "must have at least one group of checks to run")
			firstCheck := tt.want[0]
			// Check for this before create, otherwise it's blown away.
			deletionTimestamp := tt.args.params.GetDeletionTimestamp()
			createErr := reconciler.Create(testContext, &tt.args.params)
			if !firstCheck.validateErr(t, createErr) {
				return
			}
			if deletionTimestamp != nil {
				err := reconciler.Delete(testContext, &tt.args.params, client.PropagationPolicy(metav1.DeletePropagationForeground))
				assert.NoError(t, err)
			}
			req := k8sreconcile.Request{
				NamespacedName: nsn,
			}
			got, reconcileErr := reconciler.Reconcile(testContext, req)
			if !firstCheck.wantErr(t, reconcileErr) {
				require.NoError(t, reconciler.Delete(testContext, &tt.args.params))
				return
			}
			assert.Equal(t, firstCheck.result, got)
			for _, check := range firstCheck.checks {
				check(t, tt.args.params)
			}
			if createErr == nil && deletionTimestamp == nil {
				assertCollectorReadyStatus(t, nsn)
			}
			// run the next set of checks
			for pid, updateParam := range tt.args.updates {
				existing := v1beta1.OpenTelemetryCollector{}
				found, err := populateObjectIfExists(t, &existing, nsn)
				assert.True(t, found)
				assert.NoError(t, err)

				updateParam.SetResourceVersion(existing.ResourceVersion)
				updateParam.SetUID(existing.UID)
				err = reconciler.Update(testContext, &updateParam)
				assert.NoError(t, err)
				if err != nil {
					continue
				}
				req := k8sreconcile.Request{
					NamespacedName: nsn,
				}
				_, err = reconciler.Reconcile(testContext, req)
				// account for already checking the initial group
				checkGroup := tt.want[pid+1]
				if !checkGroup.wantErr(t, err) {
					return
				}
				assert.Equal(t, checkGroup.result, got)
				for _, check := range checkGroup.checks {
					check(t, updateParam)
				}
				if createErr == nil && deletionTimestamp == nil {
					assertCollectorReadyStatus(t, nsn)
				}
			}
			// Only delete upon a successful creation
			if createErr == nil {
				require.NoError(t, k8sClient.Delete(testContext, &tt.args.params))
			}
		})
	}
}

// TestOpenTelemetryCollectorReconciler_RemoveDisabled starts off with optional resources enabled, and then disables
// them one by one to ensure they're actually deleted.
func TestOpenTelemetryCollectorReconciler_RemoveDisabled(t *testing.T) {
	expectedStartingResourceCount := 7
	startingCollector := &v1beta1.OpenTelemetryCollector{
		ObjectMeta: metav1.ObjectMeta{
			Name: "placeholder",
		},
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			TargetAllocator: v1beta1.TargetAllocatorEmbedded{
				Enabled: true,
				PrometheusCR: v1beta1.TargetAllocatorPrometheusCR{
					Enabled: true,
				},
			},
			Mode: v1beta1.ModeStatefulSet,
			Observability: v1beta1.ObservabilitySpec{
				Metrics: v1beta1.MetricsConfigSpec{
					EnableMetrics: true,
				},
			},
			Config: v1beta1.Config{
				Receivers: v1beta1.AnyConfig{
					Object: map[string]any{
						"prometheus": map[string]any{
							"config": map[string]any{
								"scrape_configs": []any{},
							},
						},
					},
				},
				Exporters: v1beta1.AnyConfig{
					Object: map[string]any{
						"nop": map[string]any{},
					},
				},
				Service: v1beta1.Service{
					Pipelines: map[string]*v1beta1.Pipeline{
						"logs": {
							Exporters: []string{"nop"},
							Receivers: []string{"nop"},
						},
					},
				},
			},
		},
	}

	testCases := []struct {
		name                          string
		mutateCollector               func(*v1beta1.OpenTelemetryCollector)
		expectedResourcesDeletedCount int
	}{
		{
			name: "disable targetallocator",
			mutateCollector: func(obj *v1beta1.OpenTelemetryCollector) {
				obj.Spec.TargetAllocator.Enabled = false
			},
			expectedResourcesDeletedCount: 1,
		},
		{
			name: "disable metrics",
			mutateCollector: func(obj *v1beta1.OpenTelemetryCollector) {
				obj.Spec.Observability.Metrics.EnableMetrics = false
			},
			expectedResourcesDeletedCount: 1,
		},
		{
			name: "disable default service account",
			mutateCollector: func(obj *v1beta1.OpenTelemetryCollector) {
				obj.Spec.ServiceAccount = "placeholder"
			},
			expectedResourcesDeletedCount: 1,
		},
	}

	testCtx := t.Context()
	cfg := config.Config{
		CollectorImage:              "default-collector",
		TargetAllocatorImage:        "default-ta-allocator",
		CollectorConfigMapEntry:     "collector.yaml",
		OpenShiftRoutesAvailability: openshift.RoutesAvailable,
		PrometheusCRAvailability:    prometheus.Available,
		TargetAllocatorAvailability: targetallocator.Available,
		EnableInstrumentationCRDs:   true,
	}
	reconciler := createTestReconciler(t, testCtx, cfg)

	// the base query for the underlying objects
	opts := []client.ListOption{
		client.InNamespace(startingCollector.Namespace),
		client.MatchingLabels(map[string]string{
			"app.kubernetes.io/managed-by": "opentelemetry-operator",
		}),
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			namespace, err := createRandomNamespace(t.Context(), k8sClient)
			require.NoError(t, err)
			t.Cleanup(func() {
				delErr := k8sClient.Delete(context.WithoutCancel(t.Context()), namespace)
				assert.NoError(t, delErr)
			})
			collectorName := sanitizeResourceName(tc.name)
			collector := startingCollector.DeepCopy()
			collector.Name = collectorName
			collector.Namespace = namespace.Name
			nsn := types.NamespacedName{Name: collector.Name, Namespace: collector.Namespace}
			clientCtx := t.Context()
			err = reconciler.Create(clientCtx, collector)
			require.NoError(t, err)
			t.Cleanup(func() {
				deleteErr := reconciler.Delete(context.WithoutCancel(clientCtx), collector)
				require.NoError(t, deleteErr)
			})
			err = k8sClient.Get(clientCtx, nsn, collector)
			require.NoError(t, err)
			req := k8sreconcile.Request{
				NamespacedName: nsn,
			}

			_, reconcileErr := reconciler.Reconcile(clientCtx, req)
			require.NoError(t, reconcileErr)

			list, listErr := getAllOwnedResources(clientCtx, reconciler, collector, opts...)
			require.NoError(t, listErr)
			require.Len(t, list, expectedStartingResourceCount)

			err = k8sClient.Get(clientCtx, nsn, collector)
			require.NoError(t, err)
			tc.mutateCollector(collector)
			err = reconciler.Update(clientCtx, collector)
			require.NoError(t, err)

			_, reconcileErr = reconciler.Reconcile(clientCtx, req)
			require.NoError(t, reconcileErr)

			expectedResourceCount := expectedStartingResourceCount - tc.expectedResourcesDeletedCount
			list, listErr = getAllOwnedResources(clientCtx, reconciler, collector, opts...)
			require.NoError(t, listErr)
			require.Len(t, list, expectedResourceCount)
		})
	}
}

func TestOpenTelemetryCollectorReconciler_VersionedConfigMaps(t *testing.T) {
	collectorName := sanitizeResourceName(t.Name())
	collector := &v1beta1.OpenTelemetryCollector{
		ObjectMeta: metav1.ObjectMeta{
			Name:      collectorName,
			Namespace: metav1.NamespaceDefault,
		},
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
				PodDisruptionBudget: &v1beta1.PodDisruptionBudgetSpec{},
			},
			ConfigVersions: 1,
			Mode:           v1beta1.ModeStatefulSet,
			Config: v1beta1.Config{
				Receivers: v1beta1.AnyConfig{
					Object: map[string]any{
						"nop": map[string]any{},
					},
				},
				Exporters: v1beta1.AnyConfig{
					Object: map[string]any{
						"nop": map[string]any{},
					},
				},
				Service: v1beta1.Service{
					Pipelines: map[string]*v1beta1.Pipeline{
						"logs": {
							Exporters: []string{"nop"},
							Receivers: []string{"nop"},
						},
					},
				},
			},
		},
	}

	testCtx := t.Context()
	cfg := config.Config{
		CollectorImage:              "default-collector",
		TargetAllocatorImage:        "default-ta-allocator",
		CollectorConfigMapEntry:     "collector.yaml",
		OpenShiftRoutesAvailability: openshift.RoutesAvailable,
		EnableInstrumentationCRDs:   true,
	}
	reconciler := createTestReconciler(t, testCtx, cfg)

	nsn := types.NamespacedName{Name: collector.Name, Namespace: collector.Namespace}
	// the base query for the underlying objects
	opts := []client.ListOption{
		client.InNamespace(collector.Namespace),
		client.MatchingLabels(map[string]string{
			"app.kubernetes.io/managed-by": "opentelemetry-operator",
			"app.kubernetes.io/instance":   naming.Truncate("%s.%s", 63, nsn.Namespace, nsn.Name),
		}),
	}

	clientCtx := t.Context()
	configMapCount := func() int {
		configMaps := &v1.ConfigMapList{}
		require.NoError(t, k8sClient.List(clientCtx, configMaps, opts...))
		return len(configMaps.Items)
	}
	err := reconciler.Create(clientCtx, collector)
	require.NoError(t, err)
	t.Cleanup(func() {
		deleteErr := reconciler.Delete(context.WithoutCancel(clientCtx), collector)
		require.NoError(t, deleteErr)
	})
	err = k8sClient.Get(clientCtx, nsn, collector)
	require.NoError(t, err)
	req := k8sreconcile.Request{
		NamespacedName: nsn,
	}
	_, reconcileErr := reconciler.Reconcile(clientCtx, req)
	require.NoError(t, reconcileErr)

	require.Equal(t, 1, configMapCount())

	// modify the ConfigMap, it should be kept
	// wait a second first, as K8s creation timestamps only have second precision
	time.Sleep(time.Second)
	err = k8sClient.Get(clientCtx, nsn, collector)
	require.NoError(t, err)
	collector.Spec.Config.Exporters.Object["debug"] = map[string]any{}
	err = reconciler.Update(clientCtx, collector)
	require.NoError(t, err)

	_, reconcileErr = reconciler.Reconcile(clientCtx, req)
	require.NoError(t, reconcileErr)

	require.Equal(t, 2, configMapCount())

	// modify the ConfigMap again, the oldest one is still kept, but is dropped after next reconciliation
	// wait a second first, as K8s creation timestamps only have second precision
	time.Sleep(time.Second)
	err = k8sClient.Get(clientCtx, nsn, collector)
	require.NoError(t, err)
	collector.Spec.Config.Exporters.Object["debug/2"] = map[string]any{}
	err = reconciler.Update(clientCtx, collector)
	require.NoError(t, err)

	_, reconcileErr = reconciler.Reconcile(clientCtx, req)
	require.NoError(t, reconcileErr)

	require.Equal(t, 3, configMapCount())

	_, reconcileErr = reconciler.Reconcile(clientCtx, req)
	require.NoError(t, reconcileErr)

	require.Equal(t, 2, configMapCount())
}

func TestOpAMPBridgeReconciler_Reconcile(t *testing.T) {
	addedMetadataDeployment := opampBridgeParams()
	addedMetadataDeployment.OpAMPBridge.Labels = map[string]string{
		labelName: labelVal,
	}
	addedMetadataDeployment.OpAMPBridge.Spec.PodAnnotations = map[string]string{
		annotationName: annotationVal,
	}
	deploymentExtraPorts := opampBridgeParams()
	deploymentExtraPorts.OpAMPBridge.Spec.Ports = append(deploymentExtraPorts.OpAMPBridge.Spec.Ports, extraPorts.ServicePort)

	type args struct {
		params manifests.Params
		// an optional list of updates to supply after the initial object
		updates []manifests.Params
	}
	type want struct {
		// result check
		result controllerruntime.Result
		// a check to run against the current state applied
		checks []check[v1alpha1.OpAMPBridge]
		// if an error from creation validation is expected
		validateErr assert.ErrorAssertionFunc
		// if an error from reconciliation is expected
		wantErr assert.ErrorAssertionFunc
	}
	tests := []struct {
		name string
		args args
		want []want
	}{
		{
			name: "deployment opamp-bridge",
			args: args{
				params:  addedMetadataDeployment,
				updates: []manifests.Params{deploymentExtraPorts},
			},
			want: []want{
				{
					result: controllerruntime.Result{},
					checks: []check[v1alpha1.OpAMPBridge]{
						func(t *testing.T, params v1alpha1.OpAMPBridge) {
							d := appsv1.Deployment{}
							exists, err := populateObjectIfExists(t, &d, namespacedObjectName(naming.OpAMPBridge(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							assert.Equal(t, int32(1), *d.Spec.Replicas)
							assert.Contains(t, d.Spec.Template.Annotations, annotationName)
							assert.Contains(t, d.Labels, labelName)
							exists, err = populateObjectIfExists(t, &v1.Service{}, namespacedObjectName(naming.OpAMPBridgeService(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							exists, err = populateObjectIfExists(t, &v1.ServiceAccount{}, namespacedObjectName(naming.OpAMPBridgeServiceAccount(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
				{
					result: controllerruntime.Result{},
					checks: []check[v1alpha1.OpAMPBridge]{
						func(t *testing.T, params v1alpha1.OpAMPBridge) {
							d := appsv1.Deployment{}
							exists, err := populateObjectIfExists(t, &d, namespacedObjectName(naming.OpAMPBridge(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							// confirm that we don't remove annotations and labels even if we don't set them
							assert.Contains(t, d.Spec.Template.Annotations, annotationName)
							assert.Contains(t, d.Labels, labelName)
							actual := v1.Service{}
							exists, err = populateObjectIfExists(t, &actual, namespacedObjectName(naming.OpAMPBridgeService(params.Name), params.Namespace))
							assert.NoError(t, err)
							assert.True(t, exists)
							assert.Contains(t, actual.Spec.Ports, extraPorts.ServicePort)
						},
					},
					wantErr:     assert.NoError,
					validateErr: assert.NoError,
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testContext := t.Context()
			nsn := types.NamespacedName{Name: tt.args.params.OpAMPBridge.Name, Namespace: tt.args.params.OpAMPBridge.Namespace}
			cfg := config.Config{
				CollectorImage:                    "default-collector",
				TargetAllocatorImage:              "default-ta-allocator",
				OperatorOpAMPBridgeImage:          "default-opamp-bridge",
				OperatorOpAMPBridgeConfigMapEntry: "remoteconfiguration.yaml",
				CollectorConfigMapEntry:           "collector.yaml",
				TargetAllocatorConfigMapEntry:     "targetallocator.yaml",
				EnableInstrumentationCRDs:         true,
			}
			reconciler := controllers.NewOpAMPBridgeReconciler(controllers.OpAMPBridgeReconcilerParams{
				Client:   k8sClient,
				Log:      logger,
				Scheme:   testScheme,
				Recorder: events.NewFakeRecorder(20),
				Config:   cfg,
			})
			assert.True(t, len(tt.want) > 0, "must have at least one group of checks to run")
			firstCheck := tt.want[0]
			createErr := k8sClient.Create(testContext, &tt.args.params.OpAMPBridge)
			if !firstCheck.validateErr(t, createErr) {
				return
			}
			req := k8sreconcile.Request{
				NamespacedName: nsn,
			}
			got, reconcileErr := reconciler.Reconcile(testContext, req)
			if !firstCheck.wantErr(t, reconcileErr) {
				require.NoError(t, k8sClient.Delete(testContext, &tt.args.params.OpAMPBridge))
				return
			}
			assert.Equal(t, firstCheck.result, got)
			for _, check := range firstCheck.checks {
				check(t, tt.args.params.OpAMPBridge)
			}
			// run the next set of checks
			for pid, updateParam := range tt.args.updates {
				existing := v1alpha1.OpAMPBridge{}
				found, err := populateObjectIfExists(t, &existing, nsn)
				assert.True(t, found)
				assert.NoError(t, err)

				updateParam.OpAMPBridge.SetResourceVersion(existing.ResourceVersion)
				updateParam.OpAMPBridge.SetUID(existing.UID)
				err = k8sClient.Update(testContext, &updateParam.OpAMPBridge)
				assert.NoError(t, err)
				if err != nil {
					continue
				}
				req := k8sreconcile.Request{
					NamespacedName: nsn,
				}
				_, err = reconciler.Reconcile(testContext, req)
				// account for already checking the initial group
				checkGroup := tt.want[pid+1]
				if !checkGroup.wantErr(t, err) {
					return
				}
				assert.Equal(t, checkGroup.result, got)
				for _, check := range checkGroup.checks {
					check(t, updateParam.OpAMPBridge)
				}
			}
			// Only delete upon a successful creation
			if createErr == nil {
				require.NoError(t, k8sClient.Delete(testContext, &tt.args.params.OpAMPBridge))
			}
		})
	}
}

func TestSkipWhenInstanceDoesNotExist(t *testing.T) {
	// prepare
	cfg := config.New()
	nsn := types.NamespacedName{Name: "non-existing-my-instance", Namespace: "default"}
	reconciler := controllers.NewReconciler(controllers.Params{
		Client: k8sClient,
		Log:    logger,
		Scheme: scheme.Scheme,
		Config: cfg,
	})

	// test
	req := k8sreconcile.Request{
		NamespacedName: nsn,
	}
	_, err := reconciler.Reconcile(t.Context(), req)

	// verify
	assert.NoError(t, err)
}

func TestRegisterWithManager(t *testing.T) {
	t.Skip("this test requires a real cluster, otherwise the GetConfigOrDie will die")

	// prepare
	mgr, err := manager.New(k8sconfig.GetConfigOrDie(), manager.Options{})
	require.NoError(t, err)

	reconciler := controllers.NewReconciler(controllers.Params{})

	// test
	err = reconciler.SetupWithManager(mgr)

	// verify
	assert.NoError(t, err)
}

func TestOpenTelemetryCollectorReconciler_Finalizer(t *testing.T) {
	configYaml := `
processors:
  k8sattributes:
receivers:
  otlp:
    protocols:
      grpc:

exporters:
  debug:

service:
  pipelines:
    traces:
      receivers: [otlp]
      processors: [k8sattributes]
      exporters: [debug]
`
	var otelConfig v1beta1.Config
	require.NoError(t, yaml.Unmarshal([]byte(configYaml), &otelConfig))
	otelcol := &v1beta1.OpenTelemetryCollector{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "otel-k8sattrs",
			Namespace: "test-finalizer",
		},
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			Mode:   v1beta1.ModeDeployment,
			Config: otelConfig,
		},
	}

	ns := &v1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: otelcol.Namespace,
		},
	}
	clientErr := k8sClient.Create(t.Context(), ns)
	require.NoError(t, clientErr)

	testCtx := t.Context()

	cfg := config.Config{
		CollectorImage:                    "default-collector",
		TargetAllocatorImage:              "default-ta-allocator",
		CollectorConfigMapEntry:           "collector.yaml",
		OperatorOpAMPBridgeConfigMapEntry: "remoteconfiguration.yaml",
		EnableInstrumentationCRDs:         true,
		Internal: config.Internal{
			CreateClusterRBACPermissions: autoRBAC.Available,
		},
	}
	reconciler := createTestReconciler(t, testCtx, cfg)

	clientErr = reconciler.Create(t.Context(), otelcol)
	require.NoError(t, clientErr)

	nsn := types.NamespacedName{Name: otelcol.Name, Namespace: otelcol.Namespace}
	req := k8sreconcile.Request{
		NamespacedName: nsn,
	}
	reconcile, reconcileErr := reconciler.Reconcile(t.Context(), req)
	require.NoError(t, reconcileErr)
	require.Zero(t, reconcile.RequeueAfter)

	colClusterRole := &rbacv1.ClusterRole{}
	clientErr = k8sClient.Get(t.Context(), types.NamespacedName{
		Name: naming.ClusterRole(otelcol.Name, otelcol.Namespace),
	}, colClusterRole)
	require.NoError(t, clientErr)
	colClusterRoleBinding := &rbacv1.ClusterRoleBinding{}
	clientErr = k8sClient.Get(t.Context(), types.NamespacedName{
		Name: naming.ClusterRoleBinding(otelcol.Name, otelcol.Namespace),
	}, colClusterRoleBinding)
	require.NoError(t, clientErr)

	// delete collector and check if the cluster role was deleted
	clientErr = reconciler.Delete(t.Context(), otelcol)
	require.NoError(t, clientErr)

	reconcile, reconcileErr = reconciler.Reconcile(t.Context(), req)
	require.NoError(t, reconcileErr)
	require.Zero(t, reconcile.RequeueAfter)

	clientErr = k8sClient.Get(t.Context(), types.NamespacedName{
		Name: naming.ClusterRole(otelcol.Name, otelcol.Namespace),
	}, colClusterRole)
	require.Error(t, clientErr)
	clientErr = k8sClient.Get(t.Context(), types.NamespacedName{
		Name: naming.ClusterRoleBinding(otelcol.Name, otelcol.Namespace),
	}, colClusterRoleBinding)
	require.Error(t, clientErr)
}

// TestOpenTelemetryCollectorReconciler_FinalizerWithPartialRBACPermissions checks that a collector is deleted when the
// operator may manage only one scope of RBAC, cluster or namespaced. Listing a type the operator may not list through
// the cached client never returns: its informer waits for a sync that a forbidden list never completes.
func TestOpenTelemetryCollectorReconciler_FinalizerWithPartialRBACPermissions(t *testing.T) {
	for _, tc := range []struct {
		name string
		// rbacResources are the RBAC resources the operator may manage.
		rbacResources []string
		internal      config.Internal
		// filterNamespace makes the k8sattributes processor watch another namespace, which gets a Role.
		filterNamespace bool
	}{
		{
			name:          "cluster-rbac-only",
			rbacResources: []string{"clusterroles", "clusterrolebindings"},
			internal: config.Internal{
				CreateClusterRBACPermissions:    autoRBAC.Available,
				CreateNamespacedRBACPermissions: autoRBAC.NotAvailable,
			},
		},
		{
			name:          "namespaced-rbac-only",
			rbacResources: []string{"roles", "rolebindings"},
			internal: config.Internal{
				CreateClusterRBACPermissions:    autoRBAC.NotAvailable,
				CreateNamespacedRBACPermissions: autoRBAC.Available,
			},
			filterNamespace: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testCtx := t.Context()
			ns, err := createRandomNamespace(testCtx, k8sClient)
			require.NoError(t, err)
			watchedNs, err := createRandomNamespace(testCtx, k8sClient)
			require.NoError(t, err)

			userName := "operator-" + tc.name
			grant := &rbacv1.ClusterRole{
				ObjectMeta: metav1.ObjectMeta{Name: userName},
				Rules: []rbacv1.PolicyRule{
					{
						APIGroups: []string{"", "apps", "autoscaling", "policy", "networking.k8s.io", "opentelemetry.io", "route.openshift.io"},
						Resources: []string{"*"},
						Verbs:     []string{"*"},
					},
					{
						APIGroups: []string{"rbac.authorization.k8s.io"},
						Resources: tc.rbacResources,
						Verbs:     []string{"*"},
					},
				},
			}
			require.NoError(t, k8sClient.Create(testCtx, grant))
			binding := &rbacv1.ClusterRoleBinding{
				ObjectMeta: metav1.ObjectMeta{Name: userName},
				RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: userName},
				Subjects:   []rbacv1.Subject{{APIGroup: rbacv1.GroupName, Kind: rbacv1.UserKind, Name: userName}},
			}
			require.NoError(t, k8sClient.Create(testCtx, binding))
			t.Cleanup(func() {
				_ = k8sClient.Delete(context.Background(), binding)
				_ = k8sClient.Delete(context.Background(), grant)
			})
			user, err := testEnv.AddUser(ctrlenvtest.User{Name: userName}, restCfg)
			require.NoError(t, err)

			processor := map[string]any{}
			if tc.filterNamespace {
				processor["filter"] = map[string]any{"namespace": watchedNs.Name}
			}
			otelcol := &v1beta1.OpenTelemetryCollector{
				ObjectMeta: metav1.ObjectMeta{Name: "otel-k8sattrs", Namespace: ns.Name},
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					Config: v1beta1.Config{
						Receivers:  v1beta1.AnyConfig{Object: map[string]any{"otlp": map[string]any{"protocols": map[string]any{"grpc": map[string]any{}}}}},
						Processors: &v1beta1.AnyConfig{Object: map[string]any{"k8sattributes": processor}},
						Exporters:  v1beta1.AnyConfig{Object: map[string]any{"debug": map[string]any{}}},
						Service: v1beta1.Service{Pipelines: map[string]*v1beta1.Pipeline{
							"traces": {Receivers: []string{"otlp"}, Processors: []string{"k8sattributes"}, Exporters: []string{"debug"}},
						}},
					},
				},
			}
			cfg := config.Config{
				CollectorImage:          "default-collector",
				TargetAllocatorImage:    "default-ta-allocator",
				CollectorConfigMapEntry: "collector.yaml",
				Internal:                tc.internal,
			}
			reconciler := createTestReconcilerWithRestConfig(t, testCtx, user.Config(), cfg, version.Get())
			require.NoError(t, reconciler.Create(testCtx, otelcol))

			req := k8sreconcile.Request{NamespacedName: types.NamespacedName{Name: otelcol.Name, Namespace: otelcol.Namespace}}
			_, err = reconciler.Reconcile(testCtx, req)
			require.NoError(t, err)

			var rbacObject client.Object
			var rbacKey types.NamespacedName
			if tc.filterNamespace {
				rbacObject = &rbacv1.Role{}
				rbacKey = types.NamespacedName{Name: naming.Role(otelcol.Name, watchedNs.Name), Namespace: watchedNs.Name}
			} else {
				rbacObject = &rbacv1.ClusterRole{}
				rbacKey = types.NamespacedName{Name: naming.ClusterRole(otelcol.Name, otelcol.Namespace)}
			}
			require.NoError(t, k8sClient.Get(testCtx, rbacKey, rbacObject), "the collector's RBAC was not created")

			require.NoError(t, reconciler.Delete(testCtx, otelcol))
			// A reconcile that waits for an informer that never syncs only returns when its context ends.
			deleteCtx, cancelDelete := context.WithTimeout(testCtx, 15*time.Second)
			defer cancelDelete()
			_, err = reconciler.Reconcile(deleteCtx, req)
			require.NoError(t, err)

			assert.EventuallyWithT(t, func(collect *assert.CollectT) {
				getErr := k8sClient.Get(testCtx, req.NamespacedName, &v1beta1.OpenTelemetryCollector{})
				assert.True(collect, apierrors.IsNotFound(getErr), "collector still exists: %v", getErr)
			}, 10*time.Second, 100*time.Millisecond)
			err = k8sClient.Get(testCtx, rbacKey, rbacObject)
			assert.True(t, apierrors.IsNotFound(err), "the collector's RBAC was not deleted: %v", err)
		})
	}
}

func TestUpgrade(t *testing.T) {
	testCtx := t.Context()

	cfg := config.Config{
		CollectorImage:                "default-collector",
		TargetAllocatorImage:          "default-ta-allocator",
		CollectorConfigMapEntry:       "collector.yaml",
		TargetAllocatorConfigMapEntry: "remoteconfiguration.yaml",
		EnableInstrumentationCRDs:     true,
	}
	reconciler := createTestReconcilerWithVersion(
		t, testCtx,
		cfg,
		version.Version{OpenTelemetryCollector: upgrade.Latest.String()},
	)

	for _, tt := range []struct {
		name          string
		input         v1beta1.OpenTelemetryCollector
		expectRequeue bool
		expected      check[v1beta1.OpenTelemetryCollector]
	}{
		{
			name: "needs-upgrade",
			input: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Args: map[string]string{
							// this feature gate will be removed in the 0.110.0 upgrade step
							"feature-gates": "-component.UseLocalHostAsDefaultHost",
						},
					},
					Config: v1beta1.Config{
						Receivers: v1beta1.AnyConfig{
							Object: map[string]any{
								"nop": map[string]any{},
							},
						},
						Exporters: v1beta1.AnyConfig{
							Object: map[string]any{
								"nop": map[string]any{},
							},
						},
						Service: v1beta1.Service{
							Pipelines: map[string]*v1beta1.Pipeline{
								"traces": {
									Exporters: []string{"nop"},
									Receivers: []string{"nop"},
								},
							},
						},
					},
				},
				Status: v1beta1.OpenTelemetryCollectorStatus{
					Version: "0.109.0",
				},
			},
			expectRequeue: true,
			expected: func(t *testing.T, otelcol v1beta1.OpenTelemetryCollector) {
				assert.Equal(t, upgrade.Latest.String(), otelcol.Status.Version)
				// The '-component.UseLocalHostAsDefaultHost' feature gate was removed in the 0.110.0 upgrade step
				assert.Equal(t, "", otelcol.Spec.Args["feature-gates"])
			},
		},
		{
			name: "up-to-date",
			input: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: v1beta1.Config{
						Receivers: v1beta1.AnyConfig{
							Object: map[string]any{
								"nop": map[string]any{},
							},
						},
						Exporters: v1beta1.AnyConfig{
							Object: map[string]any{
								"nop": map[string]any{},
							},
						},
						Service: v1beta1.Service{
							Pipelines: map[string]*v1beta1.Pipeline{
								"traces": {
									Exporters: []string{"nop"},
									Receivers: []string{"nop"},
								},
							},
						},
					},
				},
				Status: v1beta1.OpenTelemetryCollectorStatus{
					Version: upgrade.Latest.String(),
				},
			},
			expectRequeue: false,
			expected: func(t *testing.T, otelcol v1beta1.OpenTelemetryCollector) {
				assert.Equal(t, upgrade.Latest.String(), otelcol.Status.Version)
			},
		},
		{
			name: "empty-version",
			input: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: v1beta1.Config{
						Receivers: v1beta1.AnyConfig{
							Object: map[string]any{
								"nop": map[string]any{},
							},
						},
						Exporters: v1beta1.AnyConfig{
							Object: map[string]any{
								"nop": map[string]any{},
							},
						},
						Service: v1beta1.Service{
							Pipelines: map[string]*v1beta1.Pipeline{
								"traces": {
									Exporters: []string{"nop"},
									Receivers: []string{"nop"},
								},
							},
						},
					},
				},
				Status: v1beta1.OpenTelemetryCollectorStatus{
					Version: "",
				},
			},
			expectRequeue: false,
			expected: func(t *testing.T, otelcol v1beta1.OpenTelemetryCollector) {
				// updateCollectorStatus() sets version.OpenTelemetryCollector(), which is 0.0.0 in unit tests
				assert.Equal(t, "0.0.0", otelcol.Status.Version)
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			otelcol := tt.input.DeepCopy()
			otelcol.Namespace = "default"
			otelcol.Name = tt.name
			nsn := types.NamespacedName{Name: otelcol.Name, Namespace: otelcol.Namespace}

			// Create otelcol CR
			err := reconciler.Create(testCtx, otelcol)
			require.NoError(t, err)

			otelcol.Status = tt.input.Status
			require.NoError(t, reconciler.Status().Update(testCtx, otelcol))

			// First reconcile
			var reconcile k8sreconcile.Result
			req := k8sreconcile.Request{NamespacedName: nsn}
			reconcile, err = reconciler.Reconcile(testCtx, req)
			require.NoError(t, err)
			require.Equal(t, tt.expectRequeue, reconcile.RequeueAfter.Nanoseconds() > 0)

			// Second reconcile (if upgrade was run)
			if reconcile.RequeueAfter.Nanoseconds() > 0 {
				time.Sleep(reconcile.RequeueAfter)

				reconcile, err = reconciler.Reconcile(testCtx, req)
				require.NoError(t, err)
				assert.Zero(t, reconcile.RequeueAfter)
			}

			// Compare upgraded CR with expected
			upgraded := v1beta1.OpenTelemetryCollector{}
			err = k8sClient.Get(ctx, nsn, &upgraded)
			require.NoError(t, err)
			tt.expected(t, upgraded)
		})
	}
}

func namespacedObjectName(name, namespace string) types.NamespacedName {
	return types.NamespacedName{
		Namespace: namespace,
		Name:      name,
	}
}

func assertCollectorReadyStatus(t *testing.T, nsn types.NamespacedName) {
	t.Helper()
	actual := &v1beta1.OpenTelemetryCollector{}
	require.NoError(t, k8sClient.Get(t.Context(), nsn, actual))
	if actual.GetDeletionTimestamp() != nil {
		return
	}
	assert.Equal(t, actual.Generation, actual.Status.ObservedGeneration)
	readyCondition := meta.FindStatusCondition(actual.Status.Conditions, "Ready")
	if assert.NotNil(t, readyCondition) {
		assert.Equal(t, metav1.ConditionTrue, readyCondition.Status)
		assert.Equal(t, actual.Generation, readyCondition.ObservedGeneration)
	}
}

func TestTLSDefaultingAtReconcileTime(t *testing.T) {
	// This test verifies that when a collector with TLS config is reconciled,
	// the TLS defaults from OperandTLSProfile are injected into the generated ConfigMap.
	// This happens at reconciliation time (ConfigMap generation), not via webhook.

	collectorName := sanitizeResourceName(t.Name())
	collector := &v1beta1.OpenTelemetryCollector{
		ObjectMeta: metav1.ObjectMeta{
			Name:      collectorName,
			Namespace: metav1.NamespaceDefault,
		},
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			Mode: v1beta1.ModeDeployment,
			Config: v1beta1.Config{
				Receivers: v1beta1.AnyConfig{
					Object: map[string]any{
						"otlp": map[string]any{
							"protocols": map[string]any{
								"grpc": map[string]any{
									"endpoint": "0.0.0.0:4317",
									"tls": map[string]any{
										"cert_file": "/certs/tls.crt",
										"key_file":  "/certs/tls.key",
									},
								},
							},
						},
					},
				},
				Exporters: v1beta1.AnyConfig{
					Object: map[string]any{
						"debug": map[string]any{},
					},
				},
				Service: v1beta1.Service{
					Pipelines: map[string]*v1beta1.Pipeline{
						"traces": {
							Receivers: []string{"otlp"},
							Exporters: []string{"debug"},
						},
					},
				},
			},
		},
	}

	testCtx := t.Context()

	// Create a config with OperandTLSProfile set (TLS 1.2 and specific cipher)
	cfg := config.Config{
		CollectorImage:          "default-collector",
		TargetAllocatorImage:    "default-ta-allocator",
		CollectorConfigMapEntry: "collector.yaml",
	}
	cfg.Internal.OperandTLSProfile = components.NewStaticTLSProfile(
		tls.VersionTLS12,
		[]uint16{tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256},
		[]tls.CurveID{tls.X25519, tls.CurveP256},
	)
	reconciler := createTestReconciler(t, testCtx, cfg)

	clientCtx := t.Context()
	err := reconciler.Create(clientCtx, collector)
	require.NoError(t, err)
	t.Cleanup(func() {
		deleteErr := reconciler.Delete(context.WithoutCancel(clientCtx), collector)
		assert.NoError(t, deleteErr)
	})

	nsn := types.NamespacedName{Name: collector.Name, Namespace: collector.Namespace}
	err = k8sClient.Get(clientCtx, nsn, collector)
	require.NoError(t, err)

	// Reconcile to generate the ConfigMap
	req := k8sreconcile.Request{NamespacedName: nsn}
	_, reconcileErr := reconciler.Reconcile(clientCtx, req)
	require.NoError(t, reconcileErr)

	// Find and verify the generated ConfigMap
	opts := []client.ListOption{
		client.InNamespace(collector.Namespace),
		client.MatchingLabels(map[string]string{
			"app.kubernetes.io/managed-by": "opentelemetry-operator",
			"app.kubernetes.io/instance":   naming.Truncate("%s.%s", 63, nsn.Namespace, nsn.Name),
		}),
	}

	configMaps := &v1.ConfigMapList{}
	require.NoError(t, k8sClient.List(clientCtx, configMaps, opts...))
	require.NotEmpty(t, configMaps.Items, "ConfigMap should be created")
	configMap := &configMaps.Items[0]

	// Parse the collector config from the ConfigMap
	collectorYAML, ok := configMap.Data["collector.yaml"]
	require.True(t, ok, "ConfigMap should contain collector.yaml")

	var configData map[string]any
	err = yaml.Unmarshal([]byte(collectorYAML), &configData)
	require.NoError(t, err)

	// Navigate to the TLS config in the OTLP receiver
	receivers, ok := configData["receivers"].(map[string]any)
	require.True(t, ok, "receivers should exist")

	otlp, ok := receivers["otlp"].(map[string]any)
	require.True(t, ok, "otlp receiver should exist")

	protocols, ok := otlp["protocols"].(map[string]any)
	require.True(t, ok, "protocols should exist")

	grpc, ok := protocols["grpc"].(map[string]any)
	require.True(t, ok, "grpc protocol should exist")

	tlsConfig, ok := grpc["tls"].(map[string]any)
	require.True(t, ok, "tls config should exist")

	// Check that min_version was injected (TLS 1.2 = "1.2")
	minVersion, ok := tlsConfig["min_version"]
	assert.True(t, ok, "min_version should be set at reconcile time")
	assert.Equal(t, "1.2", minVersion, "min_version should be 1.2 from TLS profile")

	// Check that cipher_suites was injected
	cipherSuites, ok := tlsConfig["cipher_suites"]
	assert.True(t, ok, "cipher_suites should be set at reconcile time")
	expectedCiphers := []any{"TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256"}
	assert.Equal(t, expectedCiphers, cipherSuites, "cipher_suites should match TLS profile")

	// Check that curve_preferences was injected
	curvePreferences, ok := tlsConfig["curve_preferences"]
	assert.True(t, ok, "curve_preferences should be set at reconcile time")
	expectedCurves := []any{"X25519", "P256"}
	assert.Equal(t, expectedCurves, curvePreferences, "curve_preferences should match TLS profile")
}

// getAllResources gets all the resource types owned by the controller.
func getAllOwnedResources(
	ctx context.Context,
	reconciler *controllers.OpenTelemetryCollectorReconciler,
	owner *v1beta1.OpenTelemetryCollector,
	options ...client.ListOption,
) ([]client.Object, error) {
	ownedResourceTypes := reconciler.GetOwnedResourceTypes()
	allResources := []client.Object{}
	copyOfOwner := *owner
	for _, resourceType := range ownedResourceTypes {
		list := &unstructured.UnstructuredList{}
		gvk, err := apiutil.GVKForObject(resourceType, k8sClient.Scheme())
		if err != nil {
			return nil, err
		}
		list.SetGroupVersionKind(gvk)
		err = k8sClient.List(ctx, list, options...)
		if err != nil {
			return []client.Object{}, fmt.Errorf("error listing %s: %w", gvk.Kind, err)
		}
		for _, obj := range list.Items {
			if obj.GetDeletionTimestamp() != nil {
				continue
			}

			newObj := obj
			if !IsOwnedBy(&newObj, &copyOfOwner) {
				continue
			}
			allResources = append(allResources, &newObj)
		}
	}
	return allResources, nil
}

func IsOwnedBy(obj metav1.Object, owner *v1beta1.OpenTelemetryCollector) bool {
	if obj.GetNamespace() != owner.GetNamespace() {
		labels := obj.GetLabels()
		instanceLabelValue := labels["app.kubernetes.io/instance"]
		return instanceLabelValue == naming.Truncate("%s.%s", 63, owner.Namespace, owner.Name)
	}
	ownerReferences := obj.GetOwnerReferences()
	isOwner := slices.ContainsFunc(ownerReferences, func(ref metav1.OwnerReference) bool {
		return ref.UID == owner.GetUID()
	})
	return isOwner
}

func createTestReconcilerWithVersion(t *testing.T, ctx context.Context, cfg config.Config, v version.Version) *controllers.OpenTelemetryCollectorReconciler {
	t.Helper()
	return createTestReconcilerWithRestConfig(t, ctx, restCfg, cfg, v)
}

// createTestReconcilerWithRestConfig creates a reconciler whose cached client uses the given REST configuration, so
// tests can run it as a user with limited permissions.
func createTestReconcilerWithRestConfig(t *testing.T, ctx context.Context, rc *rest.Config, cfg config.Config, v version.Version) *controllers.OpenTelemetryCollectorReconciler {
	t.Helper()
	// we need to set up caches for our reconciler
	runtimeCluster, err := runtimecluster.New(rc, func(options *runtimecluster.Options) {
		options.Scheme = testScheme
		options.Client.Cache = &client.CacheOptions{
			EnableReadYourWritesConsistency: new(true),
		}
	})
	require.NoError(t, err)
	go func() {
		startErr := runtimeCluster.Start(ctx)
		assert.NoError(t, startErr)
	}()

	cacheClient := runtimeCluster.GetClient()
	reconciler := controllers.NewReconciler(controllers.Params{
		Client:   cacheClient,
		Log:      logger,
		Scheme:   testScheme,
		Recorder: events.NewFakeRecorder(20),
		Config:   cfg,
		Version:  v,
	})
	err = reconciler.SetupCaches(runtimeCluster)
	require.NoError(t, err)
	synced := runtimeCluster.GetCache().WaitForCacheSync(ctx)
	require.True(t, synced, "caches didn't sync successfully")
	return reconciler
}

func createTestReconciler(t *testing.T, ctx context.Context, cfg config.Config) *controllers.OpenTelemetryCollectorReconciler {
	t.Helper()
	return createTestReconcilerWithVersion(t, ctx, cfg, version.Get())
}

func sanitizeResourceName(name string) string {
	sanitized := strings.ToLower(name)
	re := regexp.MustCompile("[^a-z0-9-]")
	sanitized = re.ReplaceAllString(sanitized, "-")
	return sanitized
}

func createRandomNamespace(ctx context.Context, k8sClient client.Client) (*v1.Namespace, error) {
	name := uuid.NewString()
	namespace := &v1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
		},
	}

	err := k8sClient.Create(ctx, namespace)
	if err != nil {
		return nil, err
	}
	return namespace, nil
}
