// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package operatormetrics

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/go-logr/logr"
	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/rest"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/manager"
)

var (
	// namespaceFile is the path to the namespace file for the service account.
	namespaceFile = "/var/run/secrets/kubernetes.io/serviceaccount/namespace"

	// caBundleConfigMap declares the name of the config map for the CA bundle.
	caBundleConfigMap = "serving-certs-ca-bundle"

	// prometheusCAFile declares the path for prometheus CA file for service monitors in OpenShift.
	prometheusCAFile = fmt.Sprintf("/etc/prometheus/configmaps/%s/service-ca.crt", caBundleConfigMap)

	//nolint:gosec
	// bearerTokenFile declares the path for bearer token file for service monitors.
	bearerTokenFile = "/var/run/secrets/kubernetes.io/serviceaccount/token"

	// openshiftInClusterMonitoringNamespace declares the namespace for the OpenShift in-cluster monitoring.
	openshiftInClusterMonitoringNamespace = "openshift-monitoring"

	// deleteTimeout bounds the Service Monitor cleanup on shutdown.
	deleteTimeout = 10 * time.Second
)

var _ manager.Runnable = operatorMetrics{}

type operatorMetrics struct {
	kubeClient       client.Client
	log              logr.Logger
	deleteOnShutdown bool
}

func NewOperatorMetrics(config *rest.Config, scheme *runtime.Scheme, log logr.Logger, deleteOnShutdown bool) (manager.Runnable, error) {
	kubeClient, err := client.New(config, client.Options{Scheme: scheme})
	if err != nil {
		return operatorMetrics{}, err
	}

	return operatorMetrics{
		kubeClient:       kubeClient,
		log:              log,
		deleteOnShutdown: deleteOnShutdown,
	}, nil
}

func (om operatorMetrics) Start(ctx context.Context) error {
	err := om.createOperatorMetricsServiceMonitor(ctx)
	if err != nil {
		om.log.Error(err, "error creating Service Monitor for operator metrics")
	}

	return nil
}

func (operatorMetrics) NeedLeaderElection() bool {
	return true
}

func (om operatorMetrics) caConfigMapExists() bool {
	return om.kubeClient.Get(context.Background(), client.ObjectKey{
		Name:      caBundleConfigMap,
		Namespace: openshiftInClusterMonitoringNamespace,
	}, &corev1.ConfigMap{},
	) == nil
}

func (om operatorMetrics) getOwnerReferences(ctx context.Context, namespace string) (metav1.OwnerReference, error) {
	var deploymentList appsv1.DeploymentList

	listOptions := []client.ListOption{
		client.InNamespace(namespace),
		client.MatchingLabels(map[string]string{
			"app.kubernetes.io/name": "opentelemetry-operator",
			"control-plane":          "controller-manager",
		}),
	}

	err := om.kubeClient.List(ctx, &deploymentList, listOptions...)
	if err != nil {
		return metav1.OwnerReference{}, err
	}

	if len(deploymentList.Items) == 0 {
		return metav1.OwnerReference{}, errors.New("no deployments found with the specified label")
	}
	deployment := &deploymentList.Items[0]

	ownerRef := metav1.OwnerReference{
		APIVersion: "apps/v1",
		Kind:       "Deployment",
		Name:       deployment.Name,
		UID:        deployment.UID,
	}

	return ownerRef, nil
}

func (om operatorMetrics) createOperatorMetricsServiceMonitor(ctx context.Context) error {
	rawNamespace, err := os.ReadFile(namespaceFile)
	if err != nil {
		return fmt.Errorf("error reading namespace file: %w", err)
	}
	namespace := string(rawNamespace)

	ownerRef, err := om.getOwnerReferences(ctx, namespace)
	if err != nil {
		return fmt.Errorf("error getting owner references: %w", err)
	}

	var tlsConfig *monitoringv1.TLSConfig

	if om.caConfigMapExists() {
		serviceName := fmt.Sprintf("opentelemetry-operator-controller-manager-metrics-service.%s.svc", namespace)

		tlsConfig = &monitoringv1.TLSConfig{
			TLSFilesConfig: monitoringv1.TLSFilesConfig{
				CAFile: prometheusCAFile,
			},
			SafeTLSConfig: monitoringv1.SafeTLSConfig{
				ServerName: &serviceName,
			},
		}
	} else {
		t := true
		tlsConfig = &monitoringv1.TLSConfig{
			SafeTLSConfig: monitoringv1.SafeTLSConfig{
				// metrics server uses auto-generated self-signed cert when no certificate is provided
				InsecureSkipVerify: &t,
			},
		}
	}

	sm := monitoringv1.ServiceMonitor{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "opentelemetry-operator-metrics-monitor",
			Namespace: namespace,
			Labels: map[string]string{
				"app.kubernetes.io/name":    "opentelemetry-operator",
				"app.kubernetes.io/part-of": "opentelemetry-operator",
				"control-plane":             "controller-manager",
			},
			OwnerReferences: []metav1.OwnerReference{ownerRef},
		},
		Spec: monitoringv1.ServiceMonitorSpec{
			Selector: metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app.kubernetes.io/name": "opentelemetry-operator",
				},
			},
			Endpoints: []monitoringv1.Endpoint{
				{
					BearerTokenFile: bearerTokenFile,
					Interval:        "30s",
					Path:            "/metrics",
					Scheme:          ptr.To(monitoringv1.Scheme("https")),
					ScrapeTimeout:   "10s",
					TargetPort:      &intstr.IntOrString{IntVal: 8443},
					HTTPConfigWithProxyAndTLSFiles: monitoringv1.HTTPConfigWithProxyAndTLSFiles{
						HTTPConfigWithTLSFiles: monitoringv1.HTTPConfigWithTLSFiles{
							TLSConfig: tlsConfig,
						},
					},
				},
			},
		},
	}

	err = om.kubeClient.Create(ctx, &sm)
	// The ServiceMonitor can be already there if this is a restart
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}

	<-ctx.Done()
	if !om.deleteOnShutdown {
		return nil
	}

	// ctx is canceled at this point, so the cleanup needs a context of its own.
	deleteCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), deleteTimeout)
	defer cancel()
	if err := om.kubeClient.Delete(deleteCtx, &sm); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("error deleting Service Monitor: %w", err)
	}
	return nil
}
