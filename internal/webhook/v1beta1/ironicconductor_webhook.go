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

// Package v1beta1 contains webhook implementations for ironic-operator v1beta1 API
package v1beta1

import (
	"context"
	"errors"
	"fmt"

	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	ironicv1beta1 "github.com/openstack-k8s-operators/ironic-operator/api/v1beta1"
)

// nolint:unused
// log is for logging in this package.
var ironicconductorlog = logf.Log.WithName("ironicconductor-resource")

// Static errors for webhook validation
var (
	errExpectedIronicConductorObject = errors.New("expected an IronicConductor object")
)

// SetupIronicConductorWebhookWithManager registers the webhook for
// IronicConductor in the manager.
func SetupIronicConductorWebhookWithManager(mgr ctrl.Manager) error {
	authorizer, err := NewRequestAuthorizer(mgr)
	if err != nil {
		return err
	}
	return ctrl.NewWebhookManagedBy(mgr).For(&ironicv1beta1.IronicConductor{}).
		WithValidator(&IronicConductorCustomValidator{Authorizer: authorizer}).
		Complete()
}

// NOTE: The 'path' attribute must follow a specific pattern and should not be modified directly here.
// Modifying the path for an invalid path can cause API server errors; failing to locate the webhook.
// +kubebuilder:webhook:path=/validate-ironic-openstack-org-v1beta1-ironicconductor,mutating=false,failurePolicy=fail,sideEffects=None,groups=ironic.openstack.org,resources=ironicconductors,verbs=create;update,versions=v1beta1,name=vironicconductor-v1beta1.kb.io,admissionReviewVersions=v1

// IronicConductorCustomValidator struct is responsible for validating the
// IronicConductor resource when it is created, updated, or deleted.
type IronicConductorCustomValidator struct {
	// Authorizer gates creation on the requester being trusted
	// (CVE-2026-133354).
	Authorizer *RequestAuthorizer
}

var _ webhook.CustomValidator = &IronicConductorCustomValidator{}

// ValidateCreate implements webhook.CustomValidator so a webhook will be registered for the type IronicConductor.
func (v *IronicConductorCustomValidator) ValidateCreate(ctx context.Context, obj runtime.Object) (admission.Warnings, error) {
	ironicConductor, ok := obj.(*ironicv1beta1.IronicConductor)
	if !ok {
		return nil, fmt.Errorf("%w but got %T", errExpectedIronicConductorObject, obj)
	}
	ironicconductorlog.Info("Validation for IronicConductor upon creation", "name", ironicConductor.GetName())

	if err := v.Authorizer.AuthorizeCreate(ctx, ironicConductor.GetNamespace()); err != nil {
		return nil, err
	}

	// Call the validation logic from the API package
	return ironicConductor.ValidateCreate()
}

// ValidateUpdate implements webhook.CustomValidator so a webhook will be registered for the type IronicConductor.
func (v *IronicConductorCustomValidator) ValidateUpdate(_ context.Context, oldObj, newObj runtime.Object) (admission.Warnings, error) {
	ironicConductor, ok := newObj.(*ironicv1beta1.IronicConductor)
	if !ok {
		return nil, fmt.Errorf("%w for the newObj but got %T", errExpectedIronicConductorObject, newObj)
	}
	ironicconductorlog.Info("Validation for IronicConductor upon update", "name", ironicConductor.GetName())

	// Call the validation logic from the API package
	return ironicConductor.ValidateUpdate(oldObj)
}

// ValidateDelete implements webhook.CustomValidator so a webhook will be registered for the type IronicConductor.
func (v *IronicConductorCustomValidator) ValidateDelete(_ context.Context, obj runtime.Object) (admission.Warnings, error) {
	ironicConductor, ok := obj.(*ironicv1beta1.IronicConductor)
	if !ok {
		return nil, fmt.Errorf("%w but got %T", errExpectedIronicConductorObject, obj)
	}
	ironicconductorlog.Info("Validation for IronicConductor upon deletion", "name", ironicConductor.GetName())

	// Call the validation logic from the API package
	return ironicConductor.ValidateDelete()
}
