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
var ironicapilog = logf.Log.WithName("ironicapi-resource")

// Static errors for webhook validation
var (
	errExpectedIronicAPIObject = errors.New("expected an IronicAPI object")
)

// SetupIronicAPIWebhookWithManager registers the webhook for IronicAPI in the manager.
func SetupIronicAPIWebhookWithManager(mgr ctrl.Manager) error {
	authorizer, err := NewRequestAuthorizer(mgr)
	if err != nil {
		return err
	}
	return ctrl.NewWebhookManagedBy(mgr).For(&ironicv1beta1.IronicAPI{}).
		WithValidator(&IronicAPICustomValidator{Authorizer: authorizer}).
		Complete()
}

// NOTE: The 'path' attribute must follow a specific pattern and should not be modified directly here.
// Modifying the path for an invalid path can cause API server errors; failing to locate the webhook.
// +kubebuilder:webhook:path=/validate-ironic-openstack-org-v1beta1-ironicapi,mutating=false,failurePolicy=fail,sideEffects=None,groups=ironic.openstack.org,resources=ironicapis,verbs=create;update,versions=v1beta1,name=vironicapi-v1beta1.kb.io,admissionReviewVersions=v1

// IronicAPICustomValidator struct is responsible for validating the
// IronicAPI resource when it is created, updated, or deleted.
type IronicAPICustomValidator struct {
	// Authorizer gates creation on the requester being trusted
	// (CVE-2026-133354).
	Authorizer *RequestAuthorizer
}

var _ webhook.CustomValidator = &IronicAPICustomValidator{}

// ValidateCreate implements webhook.CustomValidator so a webhook will be registered for the type IronicAPI.
func (v *IronicAPICustomValidator) ValidateCreate(ctx context.Context, obj runtime.Object) (admission.Warnings, error) {
	ironicAPI, ok := obj.(*ironicv1beta1.IronicAPI)
	if !ok {
		return nil, fmt.Errorf("%w but got %T", errExpectedIronicAPIObject, obj)
	}
	ironicapilog.Info("Validation for IronicAPI upon creation", "name", ironicAPI.GetName())

	if err := v.Authorizer.AuthorizeCreate(ctx, ironicAPI.GetNamespace()); err != nil {
		return nil, err
	}

	// Call the validation logic from the API package
	return ironicAPI.ValidateCreate()
}

// ValidateUpdate implements webhook.CustomValidator so a webhook will be registered for the type IronicAPI.
func (v *IronicAPICustomValidator) ValidateUpdate(_ context.Context, oldObj, newObj runtime.Object) (admission.Warnings, error) {
	ironicAPI, ok := newObj.(*ironicv1beta1.IronicAPI)
	if !ok {
		return nil, fmt.Errorf("%w for the newObj but got %T", errExpectedIronicAPIObject, newObj)
	}
	ironicapilog.Info("Validation for IronicAPI upon update", "name", ironicAPI.GetName())

	// Call the validation logic from the API package
	return ironicAPI.ValidateUpdate(oldObj)
}

// ValidateDelete implements webhook.CustomValidator so a webhook will be registered for the type IronicAPI.
func (v *IronicAPICustomValidator) ValidateDelete(_ context.Context, obj runtime.Object) (admission.Warnings, error) {
	ironicAPI, ok := obj.(*ironicv1beta1.IronicAPI)
	if !ok {
		return nil, fmt.Errorf("%w but got %T", errExpectedIronicAPIObject, obj)
	}
	ironicapilog.Info("Validation for IronicAPI upon deletion", "name", ironicAPI.GetName())

	// Call the validation logic from the API package
	return ironicAPI.ValidateDelete()
}
