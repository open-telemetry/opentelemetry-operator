// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package vap

import (
	"context"

	"github.com/go-logr/logr"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/manager"
)

// +kubebuilder:rbac:groups=admissionregistration.k8s.io,resources=validatingadmissionpolicies,verbs=create;get;update;list;watch
// +kubebuilder:rbac:groups=admissionregistration.k8s.io,resources=validatingadmissionpolicybindings,verbs=create;get;update;list;watch

const (
	policyName = "otel-cross-namespace-injection"
	managedBy  = "opentelemetry-operator"
)

type vapManagement struct {
	clientset kubernetes.Interface
	log       logr.Logger
}

var (
	_ manager.Runnable               = (*vapManagement)(nil)
	_ manager.LeaderElectionRunnable = (*vapManagement)(nil)
)

func NewVAPManagement(clientset kubernetes.Interface, log logr.Logger) manager.Runnable {
	return &vapManagement{
		clientset: clientset,
		log:       log,
	}
}

func (v *vapManagement) Start(ctx context.Context) error {
	if err := v.reconcilePolicy(ctx); err != nil {
		v.log.Error(err, "failed to reconcile ValidatingAdmissionPolicy")
	}
	if err := v.reconcileBinding(ctx); err != nil {
		v.log.Error(err, "failed to reconcile ValidatingAdmissionPolicyBinding")
	}

	<-ctx.Done()
	return nil
}

func (v *vapManagement) NeedLeaderElection() bool {
	return true
}

func (v *vapManagement) reconcilePolicy(ctx context.Context) error {
	desired := buildPolicy()
	client := v.clientset.AdmissionregistrationV1().ValidatingAdmissionPolicies()

	existing, err := client.Get(ctx, policyName, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			v.log.Info("creating ValidatingAdmissionPolicy", "name", policyName)
			_, err = client.Create(ctx, desired, metav1.CreateOptions{})
			return err
		}
		return err
	}

	// Adopt and update: overwrite spec and labels.
	existing.Labels = desired.Labels
	existing.Spec = desired.Spec
	v.log.Info("updating ValidatingAdmissionPolicy", "name", policyName)
	_, err = client.Update(ctx, existing, metav1.UpdateOptions{})
	return err
}

func (v *vapManagement) reconcileBinding(ctx context.Context) error {
	desired := buildBinding()
	client := v.clientset.AdmissionregistrationV1().ValidatingAdmissionPolicyBindings()

	existing, err := client.Get(ctx, policyName, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			v.log.Info("creating ValidatingAdmissionPolicyBinding", "name", policyName)
			_, err = client.Create(ctx, desired, metav1.CreateOptions{})
			return err
		}
		return err
	}

	existing.Labels = desired.Labels
	existing.Spec = desired.Spec
	v.log.Info("updating ValidatingAdmissionPolicyBinding", "name", policyName)
	_, err = client.Update(ctx, existing, metav1.UpdateOptions{})
	return err
}

func buildPolicy() *admissionregistrationv1.ValidatingAdmissionPolicy {
	failurePolicy := admissionregistrationv1.Fail
	reason := metav1.StatusReasonForbidden

	return &admissionregistrationv1.ValidatingAdmissionPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Name: policyName,
			Labels: map[string]string{
				"app.kubernetes.io/managed-by": managedBy,
			},
		},
		Spec: admissionregistrationv1.ValidatingAdmissionPolicySpec{
			FailurePolicy: &failurePolicy,
			MatchConditions: []admissionregistrationv1.MatchCondition{
				{
					Name: "has-otel-inject-annotation",
					Expression: `has(object.metadata.annotations) && object.metadata.annotations.exists(k,
  k == 'sidecar.opentelemetry.io/inject' || k.startsWith('instrumentation.opentelemetry.io/inject-'))`,
				},
			},
			MatchConstraints: &admissionregistrationv1.MatchResources{
				ResourceRules: []admissionregistrationv1.NamedRuleWithOperations{
					{
						RuleWithOperations: admissionregistrationv1.RuleWithOperations{
							Operations: []admissionregistrationv1.OperationType{admissionregistrationv1.Create},
							Rule: admissionregistrationv1.Rule{
								APIGroups:   []string{""},
								APIVersions: []string{"v1"},
								Resources:   []string{"pods"},
							},
						},
					},
				},
			},
			Variables: []admissionregistrationv1.Variable{
				{
					Name: "sa",
					Expression: `has(object.spec.serviceAccountName) && object.spec.serviceAccountName != ''
? object.spec.serviceAccountName : 'default'`,
				},
				{
					Name: "crossNamespaceRefs",
					Expression: `has(object.metadata.annotations)
? object.metadata.annotations.filter(k,
    (k == 'sidecar.opentelemetry.io/inject' ||
     (k.startsWith('instrumentation.opentelemetry.io/inject-') && !k.endsWith('-container-names')))
    && object.metadata.annotations[k].contains('/')
    && object.metadata.annotations[k].split('/')[0] != request.namespace)
: []`,
				},
			},
			Validations: []admissionregistrationv1.Validation{
				{
					Expression: `variables.crossNamespaceRefs.all(k,
  authorizer.serviceAccount(request.namespace, variables.sa)
    .group('opentelemetry.io')
    .resource(k == 'sidecar.opentelemetry.io/inject' ? 'opentelemetrycollectors' : 'instrumentations')
    .namespace(object.metadata.annotations[k].split('/')[0])
    .name(object.metadata.annotations[k].split('/')[1])
    .check('get')
    .allowed())`,
					MessageExpression: `'OpenTelemetry injection from another namespace (' + variables.crossNamespaceRefs.join(', ') +
') requires ServiceAccount ' + variables.sa + ' to have get on the referenced resource'`,
					Reason: &reason,
				},
			},
		},
	}
}

func buildBinding() *admissionregistrationv1.ValidatingAdmissionPolicyBinding {
	return &admissionregistrationv1.ValidatingAdmissionPolicyBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name: policyName,
			Labels: map[string]string{
				"app.kubernetes.io/managed-by": managedBy,
			},
		},
		Spec: admissionregistrationv1.ValidatingAdmissionPolicyBindingSpec{
			PolicyName:        policyName,
			ValidationActions: []admissionregistrationv1.ValidationAction{admissionregistrationv1.Deny},
		},
	}
}
