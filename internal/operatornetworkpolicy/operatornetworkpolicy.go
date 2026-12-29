// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package operatornetworkpolicy

import (
	"context"
	"fmt"
	"slices"

	"github.com/go-logr/logr"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes"
	toolscache "k8s.io/client-go/tools/cache"
	runtimecache "sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/manager"

	"github.com/open-telemetry/opentelemetry-operator/internal/apiserverendpoints"
)

const (
	networkPolicyName = "opentelemetry-operator"
)

type networkPolicy struct {
	clientset kubernetes.Interface
	scheme    *runtime.Scheme
	logger    logr.Logger
	tracker   *apiserverendpoints.Tracker
	mgrCache  runtimecache.Cache

	operatorNamespace          string
	operatorPodName            string
	webhookPort                int32
	metricsPort                int32
	endpointSlicePort          int32
	apiServerPodSelector       *metav1.LabelSelector
	apiServerNamespaceSelector *metav1.LabelSelector

	podSelector        metav1.LabelSelector
	apiServerEndpoints []apiserverendpoints.Endpoint
}

var (
	_ manager.Runnable               = (*networkPolicy)(nil)
	_ manager.LeaderElectionRunnable = (*networkPolicy)(nil)
)

func NewOperatorNetworkPolicy(clientset kubernetes.Interface, scheme *runtime.Scheme, options ...Option) manager.Runnable {
	n := &networkPolicy{
		clientset: clientset,
		scheme:    scheme,
		logger:    logr.Discard(),
	}

	for _, opt := range options {
		opt(n)
	}
	return n
}

type Option func(policy *networkPolicy)

// WithLogger sets the logger for the network policy reconciler.
func WithLogger(logger logr.Logger) Option {
	return func(s *networkPolicy) {
		s.logger = logger
	}
}

// WithOperatorNamespace sets the namespace of the operator and enables it in the network policy.
func WithOperatorNamespace(operatorNamespace string) Option {
	return func(s *networkPolicy) {
		s.operatorNamespace = operatorNamespace
	}
}

// WithOperatorPodName sets the name of the pod the operator runs in. It is
// used to resolve the operator's own Deployment, whose name depends on how
// the operator was installed (kustomize, Helm chart, OLM).
func WithOperatorPodName(podName string) Option {
	return func(s *networkPolicy) {
		s.operatorPodName = podName
	}
}

// WithTracker sets the API server endpoint tracker.
func WithTracker(tracker *apiserverendpoints.Tracker) Option {
	return func(s *networkPolicy) {
		s.tracker = tracker
	}
}

// WithCache sets the controller-runtime cache used to watch EndpointSlice changes.
func WithCache(c runtimecache.Cache) Option {
	return func(s *networkPolicy) {
		s.mgrCache = c
	}
}

// WithWebhookPort sets the port of the webhook and enables it in the network policy.
func WithWebhookPort(webhookPort int32) Option {
	return func(s *networkPolicy) {
		s.webhookPort = webhookPort
	}
}

// WithMetricsPort sets the port of the metrics endpoint and enables it in the network policy.
func WithMetricsPort(metricsPort int32) Option {
	return func(s *networkPolicy) {
		s.metricsPort = metricsPort
	}
}

// WithAPISererPodLabelSelector sets the label selector for the pod of the API server.
func WithAPISererPodLabelSelector(selector *metav1.LabelSelector) Option {
	return func(s *networkPolicy) {
		s.apiServerPodSelector = selector
	}
}

// WithAPISererNamespaceLabelSelector sets the label selector for the namespace of the API server.
func WithAPISererNamespaceLabelSelector(selector *metav1.LabelSelector) Option {
	return func(s *networkPolicy) {
		s.apiServerNamespaceSelector = selector
	}
}

func (n *networkPolicy) Start(ctx context.Context) error {
	ownerRef, err := n.getOwnerReference(ctx)
	if err != nil {
		return err
	}

	endpoints, _, err := n.tracker.WaitForEndpoints(ctx)
	if err != nil {
		return err
	}
	n.endpointSlicePort = n.tracker.EndpointSlicePort()
	n.apiServerEndpoints = endpoints

	if err := n.createOrUpdateNetworkPolicy(ctx, ownerRef, endpoints); err != nil {
		return err
	}

	n.logger.Info("Starting EndpointSlice watcher for API server IP changes")
	return n.watchEndpointSlices(ctx, ownerRef)
}

// watchEndpointSlices registers a handler on the manager cache's EndpointSlice informer.
// When the API server EndpointSlices change, it re-reads endpoints from the tracker
// and updates the NetworkPolicy if they differ.
func (n *networkPolicy) watchEndpointSlices(ctx context.Context, ownerRef []metav1.OwnerReference) error {
	informer, err := n.mgrCache.GetInformer(ctx, &discoveryv1.EndpointSlice{})
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}

	isAPIServer := func(obj any) bool {
		slice, ok := obj.(*discoveryv1.EndpointSlice)
		return ok && apiserverendpoints.IsAPIServerEndpointSlice(slice)
	}
	handler := toolscache.ResourceEventHandlerFuncs{
		AddFunc: func(obj any) {
			if isAPIServer(obj) {
				n.handleEndpointSliceEvent(ctx, ownerRef)
			}
		},
		UpdateFunc: func(_, obj any) {
			if isAPIServer(obj) {
				n.handleEndpointSliceEvent(ctx, ownerRef)
			}
		},
		DeleteFunc: func(obj any) {
			if isAPIServer(obj) {
				n.handleEndpointSliceEvent(ctx, ownerRef)
			}
		},
	}

	if _, err := informer.AddEventHandler(handler); err != nil {
		return err
	}

	<-ctx.Done()
	return nil
}

// handleEndpointSliceEvent re-reads the live API server endpoints from the tracker
// and updates the NetworkPolicy if they changed.
func (n *networkPolicy) handleEndpointSliceEvent(ctx context.Context, ownerRef []metav1.OwnerReference) {
	newEndpoints, _, err := n.tracker.Endpoints(ctx)
	if err != nil {
		n.logger.Error(err, "Failed to get API server endpoints")
		return
	}

	if slices.Equal(n.apiServerEndpoints, newEndpoints) {
		return
	}

	n.logger.Info("API server endpoints changed, updating NetworkPolicy")

	oldEndpoints := n.apiServerEndpoints
	oldPort := n.endpointSlicePort
	n.endpointSlicePort = n.tracker.EndpointSlicePort()
	n.apiServerEndpoints = newEndpoints

	if err := n.createOrUpdateNetworkPolicy(ctx, ownerRef, newEndpoints); err != nil {
		n.logger.Error(err, "Failed to update NetworkPolicy after endpoint change")
		n.apiServerEndpoints = oldEndpoints
		n.endpointSlicePort = oldPort
	}
}

// getOwnerReference resolves the operator deployment, caches its pod selector,
// and returns the owner reference for the NetworkPolicy.
func (n *networkPolicy) getOwnerReference(ctx context.Context) ([]metav1.OwnerReference, error) {
	operatorDep, err := n.operatorDeployment(ctx)
	if err != nil {
		return nil, err
	}
	n.podSelector = *operatorDep.Spec.Selector

	np := &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:      networkPolicyName,
			Namespace: n.operatorNamespace,
		},
	}
	if err := controllerutil.SetControllerReference(operatorDep, np, n.scheme); err != nil {
		return nil, err
	}
	return np.OwnerReferences, nil
}

// buildNetworkPolicy constructs the desired NetworkPolicy object from the current state.
func (n *networkPolicy) buildNetworkPolicy(ownerRef []metav1.OwnerReference, endpoints []apiserverendpoints.Endpoint) *networkingv1.NetworkPolicy {
	tcp := corev1.ProtocolTCP

	np := &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name:            networkPolicyName,
			Namespace:       n.operatorNamespace,
			OwnerReferences: ownerRef,
		},
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: n.podSelector,
			Ingress:     []networkingv1.NetworkPolicyIngressRule{{}},
			Egress:      append([]networkingv1.NetworkPolicyEgressRule{dnsEgressRule()}, apiServerEgressRules(endpoints)...),
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress, networkingv1.PolicyTypeEgress},
		},
	}

	if n.apiServerPodSelector != nil || n.apiServerNamespaceSelector != nil {
		if n.endpointSlicePort > 0 {
			port := intstr.FromInt32(n.endpointSlicePort)
			np.Spec.Egress = append(np.Spec.Egress, networkingv1.NetworkPolicyEgressRule{
				Ports: []networkingv1.NetworkPolicyPort{
					{Protocol: &tcp, Port: &port},
				},
				To: []networkingv1.NetworkPolicyPeer{
					{PodSelector: n.apiServerPodSelector, NamespaceSelector: n.apiServerNamespaceSelector},
				},
			})
		}
	}

	if n.webhookPort != 0 {
		webhookPort := intstr.FromInt32(n.webhookPort)
		np.Spec.Ingress[0].Ports = append(np.Spec.Ingress[0].Ports, networkingv1.NetworkPolicyPort{
			Protocol: &tcp,
			Port:     &webhookPort,
		})
	}
	if n.metricsPort != 0 {
		metricsPort := intstr.FromInt32(n.metricsPort)
		np.Spec.Ingress[0].Ports = append(np.Spec.Ingress[0].Ports, networkingv1.NetworkPolicyPort{
			Protocol: &tcp,
			Port:     &metricsPort,
		})
	}

	return np
}

// dnsEgressRule returns an egress rule allowing DNS resolution over TCP and UDP.
// The operator needs DNS to reach the API server and any configured endpoints.
func dnsEgressRule() networkingv1.NetworkPolicyEgressRule {
	tcp := corev1.ProtocolTCP
	udp := corev1.ProtocolUDP
	dnsPort := intstr.FromInt32(53)
	return networkingv1.NetworkPolicyEgressRule{
		Ports: []networkingv1.NetworkPolicyPort{
			{Protocol: &tcp, Port: &dnsPort},
			{Protocol: &udp, Port: &dnsPort},
		},
	}
}

// apiServerEgressRules returns egress rules allowing traffic to the API server, one per distinct port.
// The endpoints are expected to be sorted by port, as returned by the apiserverendpoints Tracker.
func apiServerEgressRules(endpoints []apiserverendpoints.Endpoint) []networkingv1.NetworkPolicyEgressRule {
	tcp := corev1.ProtocolTCP

	var rules []networkingv1.NetworkPolicyEgressRule
	for i, endpoint := range endpoints {
		if i == 0 || endpoint.Port != endpoints[i-1].Port { //nolint:gosec // G602: i-1 is only evaluated when i > 0 due to short-circuit.
			port := intstr.FromInt32(endpoint.Port)
			rules = append(rules, networkingv1.NetworkPolicyEgressRule{
				Ports: []networkingv1.NetworkPolicyPort{{Protocol: &tcp, Port: &port}},
			})
		}
		rule := &rules[len(rules)-1]
		rule.To = append(rule.To, networkingv1.NetworkPolicyPeer{
			IPBlock: &networkingv1.IPBlock{CIDR: endpoint.CIDR()},
		})
	}
	return rules
}

// createOrUpdateNetworkPolicy creates the NetworkPolicy if it doesn't exist, or updates it if it does.
func (n *networkPolicy) createOrUpdateNetworkPolicy(ctx context.Context, ownerRef []metav1.OwnerReference, endpoints []apiserverendpoints.Endpoint) error {
	desired := n.buildNetworkPolicy(ownerRef, endpoints)

	_, err := n.clientset.NetworkingV1().NetworkPolicies(n.operatorNamespace).Create(ctx, desired, metav1.CreateOptions{})
	if err == nil {
		n.logger.Info("Created NetworkPolicy", "name", networkPolicyName, "namespace", n.operatorNamespace)
		return nil
	}
	if !apierrors.IsAlreadyExists(err) {
		return err
	}

	existing, err := n.clientset.NetworkingV1().NetworkPolicies(n.operatorNamespace).Get(ctx, networkPolicyName, metav1.GetOptions{})
	if err != nil {
		return err
	}

	existing.Spec = desired.Spec
	existing.OwnerReferences = desired.OwnerReferences
	_, err = n.clientset.NetworkingV1().NetworkPolicies(n.operatorNamespace).Update(ctx, existing, metav1.UpdateOptions{})
	if err != nil {
		return err
	}
	n.logger.Info("Updated NetworkPolicy", "name", networkPolicyName, "namespace", n.operatorNamespace)
	return nil
}

// operatorDeployment resolves the Deployment the operator runs in by walking
// the owner references of its own pod. The deployment name cannot be assumed:
// it depends on the installation method (kustomize, Helm chart with name
// overrides, OLM).
func (n *networkPolicy) operatorDeployment(ctx context.Context) (*appsv1.Deployment, error) {
	pod, err := n.clientset.CoreV1().Pods(n.operatorNamespace).Get(ctx, n.operatorPodName, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get operator pod %q: %w", n.operatorPodName, err)
	}

	rsRef := metav1.GetControllerOf(pod)
	if rsRef == nil || rsRef.Kind != "ReplicaSet" {
		return nil, fmt.Errorf("operator pod %q is not owned by a ReplicaSet", pod.Name)
	}

	rs, err := n.clientset.AppsV1().ReplicaSets(n.operatorNamespace).Get(ctx, rsRef.Name, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get operator ReplicaSet %q: %w", rsRef.Name, err)
	}

	depRef := metav1.GetControllerOf(rs)
	if depRef == nil || depRef.Kind != "Deployment" {
		return nil, fmt.Errorf("operator ReplicaSet %q is not owned by a Deployment", rs.Name)
	}

	dep, err := n.clientset.AppsV1().Deployments(n.operatorNamespace).Get(ctx, depRef.Name, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get operator Deployment %q: %w", depRef.Name, err)
	}
	return dep, nil
}

func (*networkPolicy) NeedLeaderElection() bool {
	return true
}
