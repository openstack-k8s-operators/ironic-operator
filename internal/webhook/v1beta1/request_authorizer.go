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
	"fmt"
	"strings"

	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

// +kubebuilder:rbac:groups=authorization.k8s.io,resources=subjectaccessreviews,verbs=create

// CVE-2026-133354: OLMv0 aggregates the operator CRDs into the built-in
// namespace edit role, so any tenant with namespace-scoped edit can create
// Ironic custom resources. This operator then acts on those tenant created
// CRs with elevated privileges (privileged workload deployment, SCC use
// grants). The webhooks using this authorizer restore a boundary that RBAC
// never had: only trusted requesters may create the CRs at all.
//
// The trust decision mirrors the temporary platform mitigation
// (openstack-privileged-scc-creators ValidatingAdmissionPolicy) so behavior
// is unchanged when that policy is removed after this operator ships: a
// create is allowed for service accounts in the openstack-operators
// namespace (the umbrella openstack-operator creating sub service CRs) or
// for users authorized to use the privileged SCC in the CR's own
// namespace, used purely as a trusted requester proxy. No equivalent of
// the namespace gate policy is enforced here: any namespace may hold a
// control plane, the admin chooses it (dev-docs "restrict service CR
// creation" design); deployments can additionally scope which namespaces
// are reconciled at all through IRONIC_ALLOWED_NAMESPACES.
const (
	// trustedServiceAccountPrefix matches service accounts in the
	// namespace where the openstack-k8s-operators service operators run.
	trustedServiceAccountPrefix = "system:serviceaccount:openstack-operators:"
	// Trusted requesters are authorized against the privileged SCC even
	// though this operator only grants anyuid/nonroot-v2 to its workloads:
	// the privileged SCC permission is the trusted requester proxy the
	// platform mitigation policy checks, not a capability the operator
	// hands out.
	sccAPIGroup  = "security.openshift.io"
	sccResource  = "securitycontextconstraints"
	sccName      = "privileged"
	sccUseSuffix = "may use the privileged SecurityContextConstraint in that namespace"
)

// RequestAuthorizer authorizes the admission request from the
// context. The zero value is not usable, use NewRequestAuthorizer.
type RequestAuthorizer struct {
	client kubernetes.Interface
}

// NewRequestAuthorizer builds an authorizer performing SubjectAccessReviews
// through the API of the cluster the manager runs against.
func NewRequestAuthorizer(mgr ctrl.Manager) (*RequestAuthorizer, error) {
	client, err := kubernetes.NewForConfig(mgr.GetConfig())
	if err != nil {
		return nil, fmt.Errorf("failed to create authorization client: %w", err)
	}
	return &RequestAuthorizer{client: client}, nil
}

// AuthorizeCreate reports whether the requester of the admission request in
// ctx may create a custom resource in namespace. It fails closed: denial by
// the SubjectAccessReview, the absence of request information or an error
// from the authorization API are all rejections.
//
// Only creation is gated (matching the platform mitigation policy): the
// specification update path is covered by the OLM role aggregation opt-in
// (RHSB-2026-022 step 1), which removes tenant edit access to the CRs
// entirely.
func (a *RequestAuthorizer) AuthorizeCreate(ctx context.Context, namespace string) error {
	req, err := admission.RequestFromContext(ctx)
	if err != nil {
		return fmt.Errorf(
			"unable to authorize the request (no admission request information): %w", err)
	}

	username := req.UserInfo.Username
	if strings.HasPrefix(username, trustedServiceAccountPrefix) {
		return nil
	}

	response, err := a.client.AuthorizationV1().SubjectAccessReviews().Create(
		ctx,
		&authorizationv1.SubjectAccessReview{
			Spec: authorizationv1.SubjectAccessReviewSpec{
				User:   username,
				Groups: req.UserInfo.Groups,
				ResourceAttributes: &authorizationv1.ResourceAttributes{
					Namespace: namespace,
					Verb:      "use",
					Group:     sccAPIGroup,
					Resource:  sccResource,
					Name:      sccName,
				},
			},
		},
		metav1.CreateOptions{},
	)
	if err != nil {
		return fmt.Errorf(
			"unable to authorize %q (SubjectAccessReview failed): %w", username, err)
	}
	if !response.Status.Allowed {
		return fmt.Errorf(
			"user %q is not allowed to create this resource in namespace %q: "+
				"creation is limited to service accounts in the openstack-operators "+
				"namespace or users who %s (CVE-2026-133354)",
			username, namespace, sccUseSuffix)
	}

	return nil
}
