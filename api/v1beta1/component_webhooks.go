/*
Copyright 2026 Red Hat Inc.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1beta1

import (
	"fmt"
	"reflect"

	topologyv1 "github.com/openstack-k8s-operators/infra-operator/apis/topology/v1beta1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

// componentlog is for logging in the component webhook validators.
var componentlog = logf.Log.WithName("ironic-component-resource")

// newComponentGroupKind is the GroupKind used in Invalid errors returned by
// the standalone component validators.
func newComponentGroupKind(kind string) schema.GroupKind {
	return schema.GroupKind{Group: "ironic.openstack.org", Kind: kind}
}

// topologyRefChanged reports whether the TopologyRef is modified by an
// update. A foreign namespace reference recorded before this validation
// existed must not block otherwise unrelated updates of an existing
// component CR forever: deleting the CR still cleans the reference up
// (see EnsureDeletedTopologyRef), so only newly introduced references are
// rejected below.
func topologyRefChanged(old, current *topologyv1.TopoRef) bool {
	return !reflect.DeepEqual(old, current)
}

// validateComponentSpec is shared validation of a standalone component CR on
// create or update. The embedded template methods reject a cross namespace
// TopologyRef (CVE-2026-133354 class: a topology in a foreign namespace must
// never be finalized with the operator's cluster wide privileges).
func validateComponentSpec(name, kind, namespace string, errs field.ErrorList) (admission.Warnings, error) {
	if len(errs) != 0 {
		return nil, apierrors.NewInvalid(
			newComponentGroupKind(kind), name, errs)
	}
	return nil, nil
}

// ValidateCreate implements webhook.CustomValidator so a webhook will be
// registered for the type IronicAPI.
func (r *IronicAPI) ValidateCreate() (admission.Warnings, error) {
	componentlog.Info("validate create", "kind", "IronicAPI", "name", r.Name)
	var allErrs field.ErrorList
	basePath := field.NewPath("spec")
	allErrs = append(allErrs, r.Spec.ValidateTopology(basePath, r.Namespace)...)
	return validateComponentSpec(r.Name, "IronicAPI", r.Namespace, allErrs)
}

// ValidateUpdate implements webhook.CustomValidator so a webhook will be
// registered for the type IronicAPI.
func (r *IronicAPI) ValidateUpdate(old runtime.Object) (admission.Warnings, error) {
	componentlog.Info("validate update", "kind", "IronicAPI", "name", r.Name)
	oldAPI, ok := old.(*IronicAPI)
	if !ok || oldAPI == nil {
		return nil, apierrors.NewInternalError(fmt.Errorf("unable to convert existing object"))
	}
	var allErrs field.ErrorList
	basePath := field.NewPath("spec")
	if topologyRefChanged(oldAPI.Spec.TopologyRef, r.Spec.TopologyRef) {
		allErrs = append(allErrs, r.Spec.ValidateTopology(basePath, r.Namespace)...)
	}
	return validateComponentSpec(r.Name, "IronicAPI", r.Namespace, allErrs)
}

// ValidateDelete implements webhook.CustomValidator so a webhook will be
// registered for the type IronicAPI.
func (r *IronicAPI) ValidateDelete() (admission.Warnings, error) {
	return nil, nil
}

// ValidateCreate implements webhook.CustomValidator so a webhook will be
// registered for the type IronicConductor.
func (r *IronicConductor) ValidateCreate() (admission.Warnings, error) {
	componentlog.Info("validate create", "kind", "IronicConductor", "name", r.Name)
	var allErrs field.ErrorList
	basePath := field.NewPath("spec")
	allErrs = append(allErrs, r.Spec.ValidateTopology(basePath, r.Namespace)...)
	return validateComponentSpec(r.Name, "IronicConductor", r.Namespace, allErrs)
}

// ValidateUpdate implements webhook.CustomValidator so a webhook will be
// registered for the type IronicConductor.
func (r *IronicConductor) ValidateUpdate(old runtime.Object) (admission.Warnings, error) {
	componentlog.Info("validate update", "kind", "IronicConductor", "name", r.Name)
	oldConductor, ok := old.(*IronicConductor)
	if !ok || oldConductor == nil {
		return nil, apierrors.NewInternalError(fmt.Errorf("unable to convert existing object"))
	}
	var allErrs field.ErrorList
	basePath := field.NewPath("spec")
	if topologyRefChanged(oldConductor.Spec.TopologyRef, r.Spec.TopologyRef) {
		allErrs = append(allErrs, r.Spec.ValidateTopology(basePath, r.Namespace)...)
	}
	return validateComponentSpec(r.Name, "IronicConductor", r.Namespace, allErrs)
}

// ValidateDelete implements webhook.CustomValidator so a webhook will be
// registered for the type IronicConductor.
func (r *IronicConductor) ValidateDelete() (admission.Warnings, error) {
	return nil, nil
}

// ValidateCreate implements webhook.CustomValidator so a webhook will be
// registered for the type IronicInspector.
func (r *IronicInspector) ValidateCreate() (admission.Warnings, error) {
	componentlog.Info("validate create", "kind", "IronicInspector", "name", r.Name)
	var allErrs field.ErrorList
	basePath := field.NewPath("spec")
	allErrs = append(allErrs, r.Spec.ValidateTopology(basePath, r.Namespace)...)
	return validateComponentSpec(r.Name, "IronicInspector", r.Namespace, allErrs)
}

// ValidateUpdate implements webhook.CustomValidator so a webhook will be
// registered for the type IronicInspector.
func (r *IronicInspector) ValidateUpdate(old runtime.Object) (admission.Warnings, error) {
	componentlog.Info("validate update", "kind", "IronicInspector", "name", r.Name)
	oldInspector, ok := old.(*IronicInspector)
	if !ok || oldInspector == nil {
		return nil, apierrors.NewInternalError(fmt.Errorf("unable to convert existing object"))
	}
	var allErrs field.ErrorList
	basePath := field.NewPath("spec")
	if topologyRefChanged(oldInspector.Spec.TopologyRef, r.Spec.TopologyRef) {
		allErrs = append(allErrs, r.Spec.ValidateTopology(basePath, r.Namespace)...)
	}
	return validateComponentSpec(r.Name, "IronicInspector", r.Namespace, allErrs)
}

// ValidateDelete implements webhook.CustomValidator so a webhook will be
// registered for the type IronicInspector.
func (r *IronicInspector) ValidateDelete() (admission.Warnings, error) {
	return nil, nil
}

// ValidateCreate implements webhook.CustomValidator so a webhook will be
// registered for the type IronicNeutronAgent.
func (r *IronicNeutronAgent) ValidateCreate() (admission.Warnings, error) {
	componentlog.Info("validate create", "kind", "IronicNeutronAgent", "name", r.Name)
	var allErrs field.ErrorList
	basePath := field.NewPath("spec")
	allErrs = append(allErrs, r.Spec.ValidateTopology(basePath, r.Namespace)...)
	return validateComponentSpec(r.Name, "IronicNeutronAgent", r.Namespace, allErrs)
}

// ValidateUpdate implements webhook.CustomValidator so a webhook will be
// registered for the type IronicNeutronAgent.
func (r *IronicNeutronAgent) ValidateUpdate(old runtime.Object) (admission.Warnings, error) {
	componentlog.Info("validate update", "kind", "IronicNeutronAgent", "name", r.Name)
	oldAgent, ok := old.(*IronicNeutronAgent)
	if !ok || oldAgent == nil {
		return nil, apierrors.NewInternalError(fmt.Errorf("unable to convert existing object"))
	}
	var allErrs field.ErrorList
	basePath := field.NewPath("spec")
	if topologyRefChanged(oldAgent.Spec.TopologyRef, r.Spec.TopologyRef) {
		allErrs = append(allErrs, r.Spec.ValidateTopology(basePath, r.Namespace)...)
	}
	return validateComponentSpec(r.Name, "IronicNeutronAgent", r.Namespace, allErrs)
}

// ValidateDelete implements webhook.CustomValidator so a webhook will be
// registered for the type IronicNeutronAgent.
func (r *IronicNeutronAgent) ValidateDelete() (admission.Warnings, error) {
	return nil, nil
}
