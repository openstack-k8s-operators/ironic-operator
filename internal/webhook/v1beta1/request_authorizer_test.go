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
	"context"
	"errors"
	"strings"
	"testing"

	admissionv1 "k8s.io/api/admission/v1"
	authenticationv1 "k8s.io/api/authentication/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	ktesting "k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
)

// sarCapture records the SubjectAccessReviewSpec the authorizer submitted,
// shared between the reactor closure and the test through the struct value.
type sarCapture struct {
	created bool
	spec    authorizationv1.SubjectAccessReviewSpec
}

// fakeAuthorizer returns an authorizer whose SubjectAccessReview decision is
// controlled through allowed. The submitted review spec is recorded in the
// returned capture.
func fakeAuthorizer(allowed bool, err error) (*RequestAuthorizer, *sarCapture) {
	client := fake.NewSimpleClientset()
	capture := &sarCapture{}
	client.PrependReactor(
		"create", "subjectaccessreviews",
		func(action ktesting.Action) (bool, runtime.Object, error) {
			createAction := action.(ktesting.CreateAction)
			review, ok := createAction.GetObject().(*authorizationv1.SubjectAccessReview)
			if !ok {
				return true, nil, errors.New("unexpected object submitted for review")
			}
			capture.created = true
			capture.spec = review.Spec
			if err != nil {
				return true, nil, err
			}
			return true,
				&authorizationv1.SubjectAccessReview{
					Status: authorizationv1.SubjectAccessReviewStatus{
						Allowed: allowed,
					},
				}, nil
		},
	)
	return &RequestAuthorizer{client: client}, capture
}

func requestContextFor(username string, groups []string) context.Context {
	return admission.NewContextWithRequest(context.Background(),
		admission.Request{
			AdmissionRequest: admissionv1.AdmissionRequest{
				UserInfo: authenticationv1.UserInfo{
					Username: username,
					Groups:   groups,
				},
			},
		})
}

func TestAuthorizeCreate(t *testing.T) {
	testCases := []struct {
		name        string
		username    string
		groups      []string
		sarAllowed  bool
		sarErr      error
		wantAllowed bool
	}{
		{
			name:        "service account in the openstack-operators namespace is trusted",
			username:    "system:serviceaccount:openstack-operators:openstack-operator",
			wantAllowed: true,
		},
		{
			name:        "user allowed to use the privileged SCC is trusted",
			username:    "alice",
			sarAllowed:  true,
			wantAllowed: true,
		},
		{
			name:       "user denied the privileged SCC is rejected",
			username:   "bob",
			sarAllowed: false,
		},
		{
			name:     "a SubjectAccessReview error fails closed",
			username: "alice",
			sarErr:   errors.New("boom"),
		},
		{
			name:     "service accounts in other namespaces are not trusted by prefix",
			username: "system:serviceaccount:tenant-a:default",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			authorizer, capture := fakeAuthorizer(tc.sarAllowed, tc.sarErr)
			err := authorizer.AuthorizeCreate(
				requestContextFor(tc.username, tc.groups), "openstack")

			if tc.wantAllowed && err != nil {
				t.Fatalf("expected allowed, got: %v", err)
			}
			if !tc.wantAllowed {
				if err == nil {
					t.Fatal("expected rejection, got nil")
				}
				if !strings.Contains(err.Error(), "CVE-2026-133354") &&
					!strings.Contains(err.Error(), "boom") &&
					!strings.Contains(err.Error(), "trusted") {
					t.Errorf("rejection message should explain the denial, got: %v", err)
				}
			}

			// Trusted service accounts must not trigger a review at all.
			if strings.HasPrefix(tc.username, trustedServiceAccountPrefix) && capture.created {
				t.Error("no SubjectAccessReview should be created for trusted service accounts")
			}
		})
	}
}

func TestAuthorizeCreateFailsWithoutRequestInformation(t *testing.T) {
	authorizer, _ := fakeAuthorizer(true, nil)
	// A plain context without the admission request must fail closed.
	if err := authorizer.AuthorizeCreate(context.Background(), "openstack"); err == nil {
		t.Fatal("expected rejection when the admission request is missing")
	}
}

func TestAuthorizeCreateSCopesTheReviewToTheNamespace(t *testing.T) {
	authorizer, capture := fakeAuthorizer(true, nil)
	err := authorizer.AuthorizeCreate(
		requestContextFor("alice", []string{"devs"}), "openstack")
	if err != nil {
		t.Fatalf("expected allowed, got: %v", err)
	}
	if !capture.created {
		t.Fatal("expected a SubjectAccessReview to be created")
	}
	attrs := capture.spec.ResourceAttributes
	if attrs.Namespace != "openstack" {
		t.Errorf("review must be scoped to the CR namespace, got %q", attrs.Namespace)
	}
	if attrs.Verb != "use" || attrs.Group != sccAPIGroup ||
		attrs.Resource != sccResource || attrs.Name != sccName {
		t.Errorf("review must check privileged SCC use, got %+v", attrs)
	}
	if capture.spec.User != "alice" {
		t.Errorf("review must be for the request user, got %q", capture.spec.User)
	}
	if len(capture.spec.Groups) != 1 || capture.spec.Groups[0] != "devs" {
		t.Errorf("review must carry the request groups, got %v", capture.spec.Groups)
	}
}
