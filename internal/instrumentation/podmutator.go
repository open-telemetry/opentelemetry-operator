// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package instrumentation

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/go-logr/logr"
	v1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/internal/rbac"
	"github.com/open-telemetry/opentelemetry-operator/internal/webhook/podmutation"
)

var (
	errMultipleInstancesPossible   = errors.New("multiple OpenTelemetry Instrumentation instances available, cannot determine which one to select")
	errNoInstancesAvailable        = errors.New("no OpenTelemetry Instrumentation instances available")
	errCrossNamespaceNotAuthorized = errors.New("cross-namespace instrumentation injection not authorized")
	errCrossNamespaceDisabled      = errors.New("cross-namespace instrumentation injection is disabled")
)

type instPodMutator struct {
	Client      client.Client
	sdkInjector *sdkInjector
	Logger      logr.Logger
	Recorder    events.EventRecorder
	config      config.Config
	reviewer    rbac.SAReviewer
}

type instrumentationWithContainers struct {
	Instrumentation       *v1alpha1.Instrumentation
	Containers            []string
	AdditionalAnnotations map[string]string
}

type languageInstrumentations struct {
	Java        instrumentationWithContainers
	NodeJS      instrumentationWithContainers
	Php         instrumentationWithContainers
	Python      instrumentationWithContainers
	Ruby        instrumentationWithContainers
	DotNet      instrumentationWithContainers
	ApacheHttpd instrumentationWithContainers
	Nginx       instrumentationWithContainers
	Go          instrumentationWithContainers
	Sdk         instrumentationWithContainers
}

func instrumentationsList(langInsts *languageInstrumentations) []*instrumentationWithContainers {
	return []*instrumentationWithContainers{
		&langInsts.Java,
		&langInsts.NodeJS,
		&langInsts.Php,
		&langInsts.Python,
		&langInsts.Ruby,
		&langInsts.DotNet,
		&langInsts.ApacheHttpd,
		&langInsts.Nginx,
		&langInsts.Go,
		&langInsts.Sdk,
	}
}

// hasAnyInstrumentation returns true if any instrumentation is configured.
func (langInsts *languageInstrumentations) hasAnyInstrumentation() bool {
	for _, inst := range instrumentationsList(langInsts) {
		if inst.Instrumentation != nil {
			return true
		}
	}
	return false
}

// Check if specific containers are provided for configured instrumentation.
func (langInsts languageInstrumentations) areInstrumentedContainersCorrect() (bool, error) {
	var instrWithoutContainers int
	var instrWithContainers int
	var instrumentationWithNoContainers bool
	// Validate each enabled instrumentation independently.
	// The same target container name is allowed across different languages
	// (e.g., Java + Go on the same app container), but duplicates within a
	// single instrumentation list are still invalid.
	for _, inst := range instrumentationsList(&langInsts) {
		if inst.Instrumentation == nil {
			continue
		}

		instrWithContainers += isInstrWithContainers(*inst)
		instrWithoutContainers += isInstrWithoutContainers(*inst)

		if len(inst.Containers) == 0 {
			instrumentationWithNoContainers = true
		}

		if containerDuplicates := findDuplicatedContainers(inst.Containers); containerDuplicates != nil {
			return false, containerDuplicates
		}
	}

	// Look for mixed multiple instrumentations with and without container names.
	if instrWithoutContainers > 0 && instrWithContainers > 0 {
		return false, errors.New("incorrect instrumentation configuration - please provide container names for all instrumentations")
	}

	// Look for multiple instrumentations without container names.
	if instrWithoutContainers > 1 && instrWithContainers == 0 {
		return false, errors.New("incorrect instrumentation configuration - please provide container names for all instrumentations")
	}

	if instrWithoutContainers == 0 && instrWithContainers == 0 {
		return false, errors.New("instrumentation configuration not provided")
	}

	enabledInstrumentations := instrWithContainers + instrWithoutContainers

	if enabledInstrumentations > 1 && instrumentationWithNoContainers {
		return false, errors.New("incorrect instrumentation configuration - please provide container names for all instrumentations")
	}

	return true, nil
}

// Set containers for configured instrumentation.
func (langInsts *languageInstrumentations) setCommonInstrumentedContainers(ns corev1.Namespace, pod corev1.Pod) error {
	containersAnnotation := annotationValue(ns.ObjectMeta, pod.ObjectMeta, annotationInjectContainerName)
	if err := isValidContainersAnnotation(containersAnnotation); err != nil {
		return err
	}

	var containers []string
	if containersAnnotation == "" {
		return nil
	}
	containers = strings.Split(containersAnnotation, ",")

	for _, lang := range instrumentationsList(langInsts) {
		if lang.Instrumentation != nil {
			lang.Containers = containers
		}
	}
	return nil
}

func (langInsts *languageInstrumentations) setLanguageSpecificContainers(ns, pod metav1.ObjectMeta) error {
	inst := []struct {
		iwc        *instrumentationWithContainers
		annotation string
	}{
		{
			iwc:        &langInsts.Java,
			annotation: annotationInjectJavaContainersName,
		},
		{
			iwc:        &langInsts.NodeJS,
			annotation: annotationInjectNodeJSContainersName,
		},
		{
			iwc:        &langInsts.Php,
			annotation: annotationInjectPhpContainersName,
		},
		{
			iwc:        &langInsts.Python,
			annotation: annotationInjectPythonContainersName,
		},
		{
			iwc:        &langInsts.Ruby,
			annotation: annotationInjectRubyContainersName,
		},
		{
			iwc:        &langInsts.DotNet,
			annotation: annotationInjectDotnetContainersName,
		},
		{
			iwc:        &langInsts.Go,
			annotation: annotationInjectGoContainersName,
		},
		{
			iwc:        &langInsts.ApacheHttpd,
			annotation: annotationInjectApacheHttpdContainersName,
		},
		{
			iwc:        &langInsts.Nginx,
			annotation: annotationInjectNginxContainersName,
		},
		{
			iwc:        &langInsts.Sdk,
			annotation: annotationInjectSdkContainersName,
		},
	}

	for _, i := range inst {
		if err := setContainersFromAnnotation(i.iwc, i.annotation, ns, pod); err != nil {
			return err
		}
	}
	return nil
}

var _ podmutation.PodMutator = (*instPodMutator)(nil)

func NewMutator(logger logr.Logger, client client.Client, recorder events.EventRecorder, cfg config.Config, reviewer rbac.SAReviewer) podmutation.PodMutator {
	return &instPodMutator{
		Logger: logger,
		Client: client,
		sdkInjector: &sdkInjector{
			logger: logger,
			client: client,
		},
		Recorder: recorder,
		config:   cfg,
		reviewer: reviewer,
	}
}

func (pm *instPodMutator) Mutate(ctx context.Context, ns corev1.Namespace, pod corev1.Pod) (corev1.Pod, error) {
	logger := pm.Logger.WithValues("namespace", pod.Namespace)
	if pod.Name != "" {
		logger = logger.WithValues("name", pod.Name)
	} else if pod.GenerateName != "" {
		logger = logger.WithValues("generateName", pod.GenerateName)
	}

	// We check if Pod is already instrumented.
	if isAutoInstrumentationInjected(pod) {
		logger.Info("Skipping pod instrumentation - already instrumented")
		return pod, nil
	}

	var inst *v1alpha1.Instrumentation
	var err error

	insts := languageInstrumentations{}

	// We bail out if any annotation fails to process.

	if inst, err = pm.getInstrumentationInstance(ctx, ns, pod, annotationInjectJava); err != nil {
		// we still allow the pod to be created, but we log a message to the operator's logs
		logger.Error(err, "failed to select an OpenTelemetry Instrumentation instance for this pod")
		return pod, err
	}
	if pm.config.EnableJavaAutoInstrumentation || inst == nil {
		insts.Java.Instrumentation = inst
	} else {
		logger.Error(nil, "support for Java auto instrumentation is not enabled")
		pm.Recorder.Eventf(pod.DeepCopy(), nil, "Warning", "InstrumentationRequestRejected", "InstrumentationRequestRejected", "support for Java auto instrumentation is not enabled")
	}

	if inst, err = pm.getInstrumentationInstance(ctx, ns, pod, annotationInjectNodeJS); err != nil {
		// we still allow the pod to be created, but we log a message to the operator's logs
		logger.Error(err, "failed to select an OpenTelemetry Instrumentation instance for this pod")
		return pod, err
	}
	if pm.config.EnableNodeJSAutoInstrumentation || inst == nil {
		insts.NodeJS.Instrumentation = inst
	} else {
		logger.Error(nil, "support for NodeJS auto instrumentation is not enabled")
		pm.Recorder.Eventf(pod.DeepCopy(), nil, "Warning", "InstrumentationRequestRejected", "InstrumentationRequestRejected", "support for NodeJS auto instrumentation is not enabled")
	}

	if inst, err = pm.getInstrumentationInstance(ctx, ns, pod, annotationInjectPhp); err != nil {
		// we still allow the pod to be created, but we log a message to the operator's logs
		logger.Error(err, "failed to select an OpenTelemetry Instrumentation instance for this pod")
		return pod, err
	}
	if pm.config.EnablePhpAutoInstrumentation || inst == nil {
		insts.Php.Instrumentation = inst
		insts.Php.AdditionalAnnotations = map[string]string{
			annotationPhpPlatform:     annotationValue(ns.ObjectMeta, pod.ObjectMeta, annotationPhpPlatform),
			annotationPhpApiVersion:   annotationValue(ns.ObjectMeta, pod.ObjectMeta, annotationPhpApiVersion),
			annotationPhpThreadSafety: annotationValue(ns.ObjectMeta, pod.ObjectMeta, annotationPhpThreadSafety),
		}
	} else {
		logger.Error(nil, "support for PHP auto instrumentation is not enabled")
		pm.Recorder.Eventf(pod.DeepCopy(), nil, "Warning", "InstrumentationRequestRejected", "InstrumentationRequestRejected", "support for PHP auto instrumentation is not enabled")
	}

	if inst, err = pm.getInstrumentationInstance(ctx, ns, pod, annotationInjectPython); err != nil {
		// we still allow the pod to be created, but we log a message to the operator's logs
		logger.Error(err, "failed to select an OpenTelemetry Instrumentation instance for this pod")
		return pod, err
	}
	if pm.config.EnablePythonAutoInstrumentation || inst == nil {
		insts.Python.Instrumentation = inst
		insts.Python.AdditionalAnnotations = map[string]string{annotationPythonPlatform: annotationValue(ns.ObjectMeta, pod.ObjectMeta, annotationPythonPlatform)}
	} else {
		logger.Error(nil, "support for Python auto instrumentation is not enabled")
		pm.Recorder.Eventf(pod.DeepCopy(), nil, "Warning", "InstrumentationRequestRejected", "InstrumentationRequestRejected", "support for Python auto instrumentation is not enabled")
	}

	if inst, err = pm.getInstrumentationInstance(ctx, ns, pod, annotationInjectRuby); err != nil {
		// we still allow the pod to be created, but we log a message to the operator's logs
		logger.Error(err, "failed to select an OpenTelemetry Instrumentation instance for this pod")
		return pod, err
	}
	if pm.config.EnableRubyAutoInstrumentation || inst == nil {
		insts.Ruby.Instrumentation = inst
	} else {
		logger.Error(err, "support for Ruby auto instrumentation is not enabled")
		pm.Recorder.Eventf(pod.DeepCopy(), nil, "Warning", "InstrumentationRequestRejected", "InstrumentationRequestRejected", "support for Ruby auto instrumentation is not enabled")
	}

	if inst, err = pm.getInstrumentationInstance(ctx, ns, pod, annotationInjectDotNet); err != nil {
		// we still allow the pod to be created, but we log a message to the operator's logs
		logger.Error(err, "failed to select an OpenTelemetry Instrumentation instance for this pod")
		return pod, err
	}
	if pm.config.EnableDotNetAutoInstrumentation || inst == nil {
		insts.DotNet.Instrumentation = inst
		insts.DotNet.AdditionalAnnotations = map[string]string{annotationDotNetRuntime: annotationValue(ns.ObjectMeta, pod.ObjectMeta, annotationDotNetRuntime)}
	} else {
		logger.Error(nil, "support for .NET auto instrumentation is not enabled")
		pm.Recorder.Eventf(pod.DeepCopy(), nil, "Warning", "InstrumentationRequestRejected", "InstrumentationRequestRejected", "support for .NET auto instrumentation is not enabled")
	}

	if inst, err = pm.getInstrumentationInstance(ctx, ns, pod, annotationInjectGo); err != nil {
		// we still allow the pod to be created, but we log a message to the operator's logs
		logger.Error(err, "failed to select an OpenTelemetry Instrumentation instance for this pod")
		return pod, err
	}
	if pm.config.EnableGoAutoInstrumentation || inst == nil {
		insts.Go.Instrumentation = inst
	} else {
		logger.Error(err, "support for Go auto instrumentation is not enabled")
		pm.Recorder.Eventf(pod.DeepCopy(), nil, "Warning", "InstrumentationRequestRejected", "InstrumentationRequestRejected", "support for Go auto instrumentation is not enabled")
	}

	if inst, err = pm.getInstrumentationInstance(ctx, ns, pod, annotationInjectApacheHttpd); err != nil {
		// we still allow the pod to be created, but we log a message to the operator's logs
		logger.Error(err, "failed to select an OpenTelemetry Instrumentation instance for this pod")
		return pod, err
	}
	if pm.config.EnableApacheHttpdInstrumentation || inst == nil {
		insts.ApacheHttpd.Instrumentation = inst
	} else {
		logger.Error(nil, "support for Apache HTTPD auto instrumentation is not enabled")
		pm.Recorder.Eventf(pod.DeepCopy(), nil, "Warning", "InstrumentationRequestRejected", "InstrumentationRequestRejected", "support for Apache HTTPD auto instrumentation is not enabled")
	}

	if inst, err = pm.getInstrumentationInstance(ctx, ns, pod, annotationInjectNginx); err != nil {
		// we still allow the pod to be created, but we log a message to the operator's logs
		logger.Error(err, "failed to select an OpenTelemetry Instrumentation instance for this pod")
		return pod, err
	}
	if pm.config.EnableNginxAutoInstrumentation || inst == nil {
		insts.Nginx.Instrumentation = inst
	} else {
		logger.Error(nil, "support for Nginx auto instrumentation is not enabled")
		pm.Recorder.Eventf(pod.DeepCopy(), nil, "Warning", "InstrumentationRequestRejected", "InstrumentationRequestRejected", "support for Nginx auto instrumentation is not enabled")
	}

	if inst, err = pm.getInstrumentationInstance(ctx, ns, pod, annotationInjectSdk); err != nil {
		// we still allow the pod to be created, but we log a message to the operator's logs
		logger.Error(err, "failed to select an OpenTelemetry Instrumentation instance for this pod")
		return pod, err
	}
	insts.Sdk.Instrumentation = inst

	if !insts.hasAnyInstrumentation() {
		logger.V(1).Info("annotation not present in deployment, skipping instrumentation injection")
		return pod, nil
	}

	err = insts.setCommonInstrumentedContainers(ns, pod)
	if err != nil {
		return pod, err
	}

	if err = pm.validateInstrumentations(ctx, insts, ns.Name); err != nil {
		logger.Error(err, "failed to validate instrumentations")
		return pod, err
	}

	// We retrieve the annotation for podname
	if pm.config.EnableMultiInstrumentation {
		err = insts.setLanguageSpecificContainers(ns.ObjectMeta, pod.ObjectMeta)
		if err != nil {
			return pod, err
		}

		// We check if provided annotations and instrumentations are valid
		ok, msg := insts.areInstrumentedContainersCorrect()
		if !ok {
			logger.V(1).Error(msg, "skipping instrumentation injection")
			return pod, nil
		}
	}

	// once it's been determined that instrumentation is desired, none exists yet, and we know which instance it should talk to,
	// we should inject the instrumentation.
	modifiedPod := pod
	modifiedPod = pm.sdkInjector.inject(ctx, insts, ns, modifiedPod, pm.config)

	return modifiedPod, nil
}

func (pm *instPodMutator) getInstrumentationInstance(ctx context.Context, ns corev1.Namespace, pod corev1.Pod, instAnnotation string) (*v1alpha1.Instrumentation, error) {
	instValue := annotationValue(ns.ObjectMeta, pod.ObjectMeta, instAnnotation)

	if instValue == "" || strings.EqualFold(instValue, "false") {
		return nil, nil
	}

	if strings.EqualFold(instValue, "true") {
		if !pm.config.EnableInstrumentationCRDs {
			return &pm.config.Instrumentation, nil
		}
		inst, err := pm.selectInstrumentationInstanceFromNamespace(ctx, ns)
		if errors.Is(err, errNoInstancesAvailable) {
			pm.recordNoInstrumentationAvailable(ctx, pod, instAnnotation)
		}
		return inst, err
	}

	var instNamespacedName types.NamespacedName
	var instNamespace, instName string
	var namespaced bool
	if instNamespace, instName, namespaced = strings.Cut(instValue, "/"); namespaced {
		instNamespacedName = types.NamespacedName{Name: instName, Namespace: instNamespace}
	} else {
		instNamespacedName = types.NamespacedName{Name: instValue, Namespace: ns.Name}
	}

	otelInst := &v1alpha1.Instrumentation{}
	err := pm.Client.Get(ctx, instNamespacedName, otelInst)
	if err != nil {
		return nil, err
	}

	if namespaced && instNamespace != ns.Name {
		if pm.config.CrossNamespaceAccess == "Disabled" {
			return nil, errCrossNamespaceDisabled
		}
		if pm.reviewer != nil && pm.requiresCrossNamespaceAuth(otelInst.Spec.CrossNamespaceAccess) {
			if err := pm.checkCrossNamespaceAccess(ctx, ns.Name, pod.Spec.ServiceAccountName, instNamespace, instName); err != nil {
				return nil, err
			}
		}
	}

	return otelInst, nil
}

func (pm *instPodMutator) requiresCrossNamespaceAuth(crValue v1alpha1.CrossNamespaceAccess) bool {
	if pm.config.CrossNamespaceAccess == string(v1alpha1.CrossNamespaceAccessAuthorized) {
		return true
	}
	return crValue == v1alpha1.CrossNamespaceAccessAuthorized
}

func (pm *instPodMutator) checkCrossNamespaceAccess(ctx context.Context, podNamespace, podServiceAccount, targetNamespace, resourceName string) error {
	if podServiceAccount == "" {
		podServiceAccount = "default"
	}
	sar, err := pm.reviewer.CanAccess(ctx, podServiceAccount, podNamespace, &v1.ResourceAttributes{
		Namespace: targetNamespace,
		Verb:      "get",
		Group:     "opentelemetry.io",
		Resource:  "instrumentations",
		Name:      resourceName,
	}, nil)
	if err != nil {
		pm.Logger.Info("cross-namespace instrumentation SAR check failed",
			"podNamespace", podNamespace,
			"serviceAccount", podServiceAccount,
			"targetNamespace", targetNamespace,
			"name", resourceName,
			"error", err)
		return fmt.Errorf("%w: SAR check error for ServiceAccount %s/%s: %w", errCrossNamespaceNotAuthorized, podNamespace, podServiceAccount, err)
	}
	if !sar.Status.Allowed {
		pm.Logger.Info("cross-namespace instrumentation denied by SAR",
			"podNamespace", podNamespace,
			"serviceAccount", podServiceAccount,
			"targetNamespace", targetNamespace,
			"name", resourceName)
		return fmt.Errorf("%w: ServiceAccount %s/%s cannot get instrumentations/%s in namespace %s", errCrossNamespaceNotAuthorized, podNamespace, podServiceAccount, resourceName, targetNamespace)
	}
	return nil
}

// recordNoInstrumentationAvailable records an Event on the pod that asked for auto-instrumentation when there is no
// Instrumentation resource to select, because the pod is admitted without it and the operator log is the only other
// trace. Nothing is recorded for dry-run requests.
func (pm *instPodMutator) recordNoInstrumentationAvailable(ctx context.Context, pod corev1.Pod, instAnnotation string) {
	if req, err := admission.RequestFromContext(ctx); err == nil && req.DryRun != nil && *req.DryRun {
		return
	}
	pm.Recorder.Eventf(pod.DeepCopy(), nil, corev1.EventTypeWarning, "InstrumentationRequestRejected", "InstrumentationRequestRejected",
		"%s is set but there is no OpenTelemetry Instrumentation in the namespace to select", instAnnotation)
}

func (pm *instPodMutator) selectInstrumentationInstanceFromNamespace(ctx context.Context, ns corev1.Namespace) (*v1alpha1.Instrumentation, error) {
	var otelInsts v1alpha1.InstrumentationList
	if err := pm.Client.List(ctx, &otelInsts, client.InNamespace(ns.Name)); err != nil {
		return nil, err
	}

	switch s := len(otelInsts.Items); {
	case s == 0:
		return nil, errNoInstancesAvailable
	case s > 1:
		return nil, errMultipleInstancesPossible
	default:
		return &otelInsts.Items[0], nil
	}
}

func (pm *instPodMutator) validateInstrumentations(ctx context.Context, inst languageInstrumentations, podNamespace string) error {
	var errs []error
	for _, i := range instrumentationsList(&inst) {
		if i.Instrumentation != nil {
			if err := pm.validateInstrumentation(ctx, i.Instrumentation, podNamespace); err != nil {
				errs = append(errs, err)
			}
		}
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}

func (pm *instPodMutator) validateInstrumentation(ctx context.Context, inst *v1alpha1.Instrumentation, podNamespace string) error {
	// Check if secret and configmap exists
	// If they don't exist pod cannot start
	var errs []error
	if inst.Spec.TLS != nil {
		if inst.Spec.TLS.SecretName != "" {
			nsn := types.NamespacedName{Name: inst.Spec.TLS.SecretName, Namespace: podNamespace}
			if err := pm.Client.Get(ctx, nsn, &corev1.Secret{}); apierrors.IsNotFound(err) {
				errs = append(errs, fmt.Errorf("secret %s with certificates does not exists: %w", nsn.String(), err))
			}
		}
		if inst.Spec.TLS.ConfigMapName != "" {
			nsn := types.NamespacedName{Name: inst.Spec.TLS.ConfigMapName, Namespace: podNamespace}
			if err := pm.Client.Get(ctx, nsn, &corev1.ConfigMap{}); apierrors.IsNotFound(err) {
				errs = append(errs, fmt.Errorf("configmap %s with CA certificate does not exists: %w", nsn.String(), err))
			}
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}
