/*
Copyright 2022 Red Hat Inc.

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

// Package controller contains shared utility functions for ironic-operator controllers.
package controller

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-logr/logr"
	rabbitmqv1 "github.com/openstack-k8s-operators/infra-operator/apis/rabbitmq/v1beta1"
	topologyv1 "github.com/openstack-k8s-operators/infra-operator/apis/topology/v1beta1"
	ironicv1 "github.com/openstack-k8s-operators/ironic-operator/api/v1beta1"
	keystonev1 "github.com/openstack-k8s-operators/keystone-operator/api/v1beta1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	k8s_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/openstack-k8s-operators/lib-common/modules/common/condition"
	"github.com/openstack-k8s-operators/lib-common/modules/common/helper"
	common_rbac "github.com/openstack-k8s-operators/lib-common/modules/common/rbac"
	"github.com/openstack-k8s-operators/lib-common/modules/common/secret"
	"github.com/openstack-k8s-operators/lib-common/modules/common/util"
)

// Static errors for ironic controllers
var (
	ErrNetworkAttachmentConfig = errors.New("not all pods have interfaces with ips as configured in NetworkAttachments")
	ErrACSecretNotFound        = errors.New("ApplicationCredential secret not found")
	ErrACSecretMissingKeys     = errors.New("ApplicationCredential secret missing required keys")
	ErrOVNClientCertMissing    = errors.New("OVN DB endpoints use TLS but no OVN client cert secret is set in spec.tls.ovn")
	ErrOVNDBClusterStale       = errors.New("OVNDBCluster status not observed for the current generation")
)

// fields to index to reconcile when change
const (
	passwordSecretField     = ".spec.secret"
	caBundleSecretNameField = ".spec.tls.caBundleSecretName" // #nosec G101
	tlsAPIInternalField     = ".spec.tls.api.internal.secretName"
	tlsAPIPublicField       = ".spec.tls.api.public.secretName"
	transportURLSecretField = ".spec.transportURLSecret"
	topologyField           = ".spec.topologyRef.Name"
	authAppCredSecretField  = ".spec.auth.applicationCredentialSecret" // #nosec G101
	tlsOVNCertSecretField   = ".spec.tls.ovn.secretName"               // #nosec G101
)

var (
	ironicAPIWatchFields = []string{
		passwordSecretField,
		caBundleSecretNameField,
		tlsAPIInternalField,
		tlsAPIPublicField,
		transportURLSecretField,
		topologyField,
		authAppCredSecretField,
	}
	ironicConductorWatchFields = []string{
		passwordSecretField,
		caBundleSecretNameField,
		transportURLSecretField,
		topologyField,
		authAppCredSecretField,
	}
	ironicInspectorWatchFields = []string{
		passwordSecretField,
		caBundleSecretNameField,
		topologyField,
		authAppCredSecretField,
	}
	ironicNeutronAgentWatchFields = []string{
		passwordSecretField,
		caBundleSecretNameField,
		topologyField,
		authAppCredSecretField,
		tlsOVNCertSecretField,
	}
)

// getCommonRbacRules returns the SCC use permissions minted into the CR
// namespace. The 'privileged' SCC is required by the conductor and inspector
// pods: their init containers run as root and add capabilities (SYS_ADMIN,
// CHOWN, ...) which only the privileged SCC admits - anyuid rejects any
// capability add, as the podified CI runs demonstrated. The CVE-2026-133354
// boundary for these roles is instead the OPENSTACK_ALLOWED_NAMESPACES
// cache restriction: the mint only ever happens in a namespace an admin
// explicitly listed, and who may create the CRs at all is gated centrally
// by openstack-operator's trusted requester admission policy.
func getCommonRbacRules() []rbacv1.PolicyRule {
	return []rbacv1.PolicyRule{
		{
			APIGroups:     []string{"security.openshift.io"},
			ResourceNames: []string{"anyuid", "privileged", "nonroot-v2"},
			Resources:     []string{"securitycontextconstraints"},
			Verbs:         []string{"use"},
		},
	}
}

// getGraphicalConsoleRbacRules returns the permissions minted into the
// console namespace for the service account running the console pods. The
// privileged SCC stays in the list to match what the service pods themselves
// may use; the console namespace Role is only ever minted for a
// ServiceAccount of an IronicConductor the operator reconciles, i.e. one in
// a namespace the admin listed in OPENSTACK_ALLOWED_NAMESPACES.
func getGraphicalConsoleRbacRules() []rbacv1.PolicyRule {
	return []rbacv1.PolicyRule{
		{
			APIGroups:     []string{"security.openshift.io"},
			ResourceNames: []string{"anyuid", "privileged"},
			Resources:     []string{"securitycontextconstraints"},
			Verbs:         []string{"use"},
		},
		{
			APIGroups: []string{""},
			Resources: []string{"pods"},
			Verbs:     []string{"create", "get", "list", "watch", "update", "patch", "delete"},
		},
		{
			APIGroups: []string{""},
			Resources: []string{"secrets"},
			Verbs:     []string{"create", "get", "list", "watch", "update", "patch", "delete"},
		},
		{
			// The ironic-conductor manages a NetworkPolicy per console pod so
			// that only the BMC endpoint of the node is reachable from it.
			APIGroups: []string{"networking.k8s.io"},
			Resources: []string{"networkpolicies"},
			Verbs:     []string{"create", "get", "list", "watch", "update", "patch", "delete"},
		},
	}
}

type conditionUpdater interface {
	Set(c *condition.Condition)
	MarkTrue(t condition.Type, messageFormat string, messageArgs ...any)
	Remove(t condition.Type)
}

type topologyHandler interface {
	GetSpecTopologyRef() *topologyv1.TopoRef
	GetLastAppliedTopology() *topologyv1.TopoRef
	SetLastAppliedTopology(t *topologyv1.TopoRef)
}

func ensureTopology(
	ctx context.Context,
	helper *helper.Helper,
	instance topologyHandler,
	finalizer string,
	conditionUpdater conditionUpdater,
	defaultLabelSelector metav1.LabelSelector,
) (*topologyv1.Topology, error) {

	topology, err := topologyv1.EnsureServiceTopology(
		ctx,
		helper,
		instance.GetSpecTopologyRef(),
		instance.GetLastAppliedTopology(),
		finalizer,
		defaultLabelSelector,
	)
	if err != nil {
		conditionUpdater.Set(condition.FalseCondition(
			condition.TopologyReadyCondition,
			condition.ErrorReason,
			condition.SeverityWarning,
			condition.TopologyReadyErrorMessage,
			err.Error()))
		return nil, fmt.Errorf("waiting for Topology requirements: %w", err)
	}
	// update the Status with the last retrieved Topology (or set it to nil)
	instance.SetLastAppliedTopology(instance.GetSpecTopologyRef())
	// update the Topology condition only when a Topology is referenced and has
	// been retrieved (err == nil)
	if tr := instance.GetSpecTopologyRef(); tr != nil {
		// update the TopologyRef associated condition
		conditionUpdater.MarkTrue(
			condition.TopologyReadyCondition,
			condition.TopologyReadyMessage,
		)
	}
	return topology, nil
}

// getQuorumQueues - shared function to check for quorum queue setting in transportURL secret
func getQuorumQueues(
	ctx context.Context,
	h *helper.Helper,
	transportURLSecretName string,
	namespace string,
) (bool, error) {
	transportURLSecret, _, err := secret.GetSecret(ctx, h, transportURLSecretName, namespace)
	if err != nil {
		return false, err
	}
	quorumQueues := string(transportURLSecret.Data["quorumqueues"]) == "true"
	return quorumQueues, nil
}

// getConsoleNamespaceName returns the namespace name for console pods based on the service namespace.
// The full service namespace is used as the prefix so that distinct service namespaces
// (e.g. "openstack" and "openstack-dev") map to distinct console namespaces
// (e.g. "openstack-ironic-consoles" and "openstack-dev-ironic-consoles").
func getConsoleNamespaceName(serviceNamespace string) string {
	return serviceNamespace + "-ironic-consoles"
}

// ensureConsoleNamespace creates the console namespace if it doesn't exist
func ensureConsoleNamespace(
	ctx context.Context,
	h *helper.Helper,
	serviceNamespace string,
) error {
	consolesNamespace := getConsoleNamespaceName(serviceNamespace)

	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: consolesNamespace,
		},
	}

	op, err := controllerutil.CreateOrPatch(ctx, h.GetClient(), ns, func() error {
		// Set labels
		if ns.Labels == nil {
			ns.Labels = make(map[string]string)
		}
		ns.Labels["app"] = "ironic"
		return nil
	})

	if err != nil {
		return fmt.Errorf("failed to reconcile console namespace %s: %w", consolesNamespace, err)
	}

	if op != controllerutil.OperationResultNone {
		h.GetLogger().Info(fmt.Sprintf("Namespace %s %s", consolesNamespace, op))
	}

	return nil
}

// getGraphicalConsoleRbacResourceNames returns the names of the Role and the
// RoleBinding that reconcileGraphicalConsoleRbac manages in the console namespace.
// The names are derived from the unique IronicConductor instance name instead of the
// shared service account name, so that multiple conductor groups (which all use the
// same service account) do not overwrite each other's RBAC.
func getGraphicalConsoleRbacResourceNames(instanceName string) (string, string) {
	return instanceName + "-console-role", instanceName + "-console-rolebinding"
}

// reconcileGraphicalConsoleRbac creates a Role and RoleBinding in the console namespace
// that grants the ServiceAccount from the service namespace permissions to create console pods.
// This enables cross-namespace RBAC where the ironic ServiceAccount in the 'openstack' namespace
// can create pods and secrets in the 'openstack-ironic-consoles' namespace.
// Note: These resources cannot have owner references since cross-namespace ownership is not allowed,
// so they have to be deleted explicitly via deleteGraphicalConsoleRbac.
// instanceName is the unique IronicConductor name used to derive the Role and RoleBinding
// names, while serviceAccountName is the (possibly shared) subject of the RoleBinding.
func reconcileGraphicalConsoleRbac(
	ctx context.Context,
	h *helper.Helper,
	instance common_rbac.Reconciler,
	instanceName string,
	serviceAccountName string,
	consoleNamespace string,
	rules []rbacv1.PolicyRule,
) (ctrl.Result, error) {
	serviceNamespace := instance.RbacNamespace()
	roleName, roleBindingName := getGraphicalConsoleRbacResourceNames(instanceName)

	labels := map[string]string{
		"app":                          "ironic",
		"ironic.openstack.org/service": serviceAccountName,
	}

	// Create or update Role in the console namespace without owner references
	role := &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{
			Name:      roleName,
			Namespace: consoleNamespace,
		},
	}

	op, err := controllerutil.CreateOrPatch(ctx, h.GetClient(), role, func() error {
		// Set labels
		role.Labels = labels
		// Set rules
		role.Rules = rules
		return nil
	})

	if err != nil {
		instance.RbacConditionsSet(condition.FalseCondition(
			condition.RoleReadyCondition,
			condition.ErrorReason,
			condition.SeverityWarning,
			condition.RoleReadyErrorMessage,
			err.Error()))
		return ctrl.Result{}, err
	}

	if op != controllerutil.OperationResultNone {
		h.GetLogger().Info(fmt.Sprintf("Role %s %s in namespace %s", roleName, op, consoleNamespace))
	}

	instance.RbacConditionsSet(condition.TrueCondition(
		condition.RoleReadyCondition,
		condition.RoleReadyMessage))

	// Create or update RoleBinding in the console namespace that references the ServiceAccount
	// from the service namespace (cross-namespace reference)
	roleBinding := &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name:      roleBindingName,
			Namespace: consoleNamespace,
		},
	}

	op, err = controllerutil.CreateOrPatch(ctx, h.GetClient(), roleBinding, func() error {
		// Set labels
		roleBinding.Labels = labels
		// Set RoleRef (immutable, but safe to set on create)
		roleBinding.RoleRef = rbacv1.RoleRef{
			APIGroup: "rbac.authorization.k8s.io",
			Kind:     "Role",
			Name:     roleName,
		}
		// Set Subjects
		roleBinding.Subjects = []rbacv1.Subject{
			{
				Kind:      "ServiceAccount",
				Name:      serviceAccountName,
				Namespace: serviceNamespace,
			},
		}
		return nil
	})

	if err != nil {
		instance.RbacConditionsSet(condition.FalseCondition(
			condition.RoleBindingReadyCondition,
			condition.ErrorReason,
			condition.SeverityWarning,
			condition.RoleBindingReadyErrorMessage,
			err.Error()))
		return ctrl.Result{}, err
	}

	if op != controllerutil.OperationResultNone {
		h.GetLogger().Info(fmt.Sprintf("RoleBinding %s %s in namespace %s", roleBindingName, op, consoleNamespace))
	}

	instance.RbacConditionsSet(condition.TrueCondition(
		condition.RoleBindingReadyCondition,
		condition.RoleBindingReadyMessage))

	return ctrl.Result{}, nil
}

// deleteGraphicalConsoleRbac removes the Role and RoleBinding created by
// reconcileGraphicalConsoleRbac from the console namespace. Since these resources
// cannot be owned by the IronicConductor instance (cross-namespace ownership is not
// allowed), they are not garbage collected and must be deleted explicitly when
// graphical consoles get disabled or the instance is deleted.
// Resources that are already gone (including a missing console namespace) are ignored,
// which makes this function idempotent.
// instanceName is the unique IronicConductor name the Role and RoleBinding names are derived from.
func deleteGraphicalConsoleRbac(
	ctx context.Context,
	h *helper.Helper,
	instanceName string,
	consoleNamespace string,
) error {
	roleName, roleBindingName := getGraphicalConsoleRbacResourceNames(instanceName)

	role := &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{
			Name:      roleName,
			Namespace: consoleNamespace,
		},
	}
	if err := h.GetClient().Delete(ctx, role); err != nil {
		if !k8s_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete Role %s in namespace %s: %w", roleName, consoleNamespace, err)
		}
	} else {
		h.GetLogger().Info(fmt.Sprintf("Role %s deleted in namespace %s", roleName, consoleNamespace))
	}

	roleBinding := &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name:      roleBindingName,
			Namespace: consoleNamespace,
		},
	}
	if err := h.GetClient().Delete(ctx, roleBinding); err != nil {
		if !k8s_errors.IsNotFound(err) {
			return fmt.Errorf("failed to delete RoleBinding %s in namespace %s: %w", roleBindingName, consoleNamespace, err)
		}
	} else {
		h.GetLogger().Info(fmt.Sprintf("RoleBinding %s deleted in namespace %s", roleBindingName, consoleNamespace))
	}

	return nil
}

// setApplicationCredentialParams - shared function to set ApplicationCredential template parameters
// secretName is the name of the secret containing the application credentials
// Returns true if application credentials are available and configured
func setApplicationCredentialParams(
	ctx context.Context,
	h *helper.Helper,
	secretName string,
	namespace string,
	templateParameters map[string]interface{},
	log logr.Logger,
) error {
	templateParameters["UseApplicationCredentials"] = false

	if secretName == "" {
		return nil
	}

	acSecretObj, _, err := secret.GetSecret(ctx, h, secretName, namespace)
	if err != nil {
		if k8s_errors.IsNotFound(err) {
			log.Info("ApplicationCredential secret not found, waiting", "secret", secretName)
			return fmt.Errorf("%w: %s", ErrACSecretNotFound, secretName)
		}
		log.Error(err, "Failed to get ApplicationCredential secret", "secret", secretName)
		return err
	}
	acID, okID := acSecretObj.Data[keystonev1.ACIDSecretKey]
	acSecretVal, okSecret := acSecretObj.Data[keystonev1.ACSecretSecretKey]
	if !okID || !okSecret || len(acID) == 0 || len(acSecretVal) == 0 {
		log.Info("ApplicationCredential secret missing required keys", "secret", secretName)
		return fmt.Errorf("%w: %s", ErrACSecretMissingKeys, secretName)
	}
	templateParameters["UseApplicationCredentials"] = true
	templateParameters["ACID"] = string(acID)
	templateParameters["ACSecret"] = string(acSecretVal)
	log.Info("Using ApplicationCredentials auth", "secret", secretName)
	return nil
}

// transportURLCreator is a function type for creating/updating TransportURL
type transportURLCreator func(
	ctx context.Context,
	suffix string,
	rabbitMqConfig rabbitmqv1.RabbitMqConfig,
) (*rabbitmqv1.TransportURL, controllerutil.OperationResult, error)

// ensureNotificationsTransportURL - shared function to ensure notifications TransportURL is created and ready
// notificationsBus is the RabbitMqConfig for notifications, can be nil if not configured
// notificationsURLSecret is a pointer to the status field where the secret name will be stored
// transportURLCreate is the function to call to create/update the TransportURL
// conditionUpdater is used to update the condition status
// Returns ctrl.Result and error
func ensureNotificationsTransportURL(
	ctx context.Context,
	notificationsBus *rabbitmqv1.RabbitMqConfig,
	notificationsURLSecret **string,
	transportURLCreate transportURLCreator,
	conditionUpdater conditionUpdater,
	log logr.Logger,
) (ctrl.Result, error) {
	if notificationsBus != nil && notificationsBus.Cluster != "" {
		// Initialize status field
		*notificationsURLSecret = new(string)
		**notificationsURLSecret = ""

		notificationURL, op, err := transportURLCreate(
			ctx,
			"-notifications", // Suffix for notifications transport
			*notificationsBus,
		)
		if err != nil {
			conditionUpdater.Set(condition.FalseCondition(
				condition.NotificationBusInstanceReadyCondition,
				condition.ErrorReason,
				condition.SeverityWarning,
				condition.NotificationBusInstanceReadyErrorMessage,
				err.Error()))
			return ctrl.Result{}, err
		}

		if op != controllerutil.OperationResultNone {
			log.Info(fmt.Sprintf("Notifications TransportURL %s successfully reconciled - operation: %s", notificationURL.Name, string(op)))
		}

		**notificationsURLSecret = notificationURL.Status.SecretName

		if **notificationsURLSecret == "" {
			log.Info(fmt.Sprintf("Waiting for Notifications TransportURL %s secret to be created", notificationURL.Name))
			conditionUpdater.Set(condition.FalseCondition(
				condition.NotificationBusInstanceReadyCondition,
				condition.RequestedReason,
				condition.SeverityInfo,
				condition.NotificationBusInstanceReadyRunningMessage))
			return ctrl.Result{}, nil
		}

		conditionUpdater.MarkTrue(condition.NotificationBusInstanceReadyCondition, condition.NotificationBusInstanceReadyMessage)
	} else {
		// Notifications bus disabled. Clearing the status secret here makes the
		// regenerated config drop the notifications transport URL, so the input
		// hash changes and the workload rolls. The actual teardown of the
		// notifications TransportURL and release of its consumer finalizer is
		// deferred by the caller to the FinalizeSecretRotation section (guarded
		// on readiness), otherwise the RabbitMQ user backing the secret would be
		// revoked while pods still use it. Remove the NotificationBus ready
		// condition so it does not linger stale after being disabled.
		*notificationsURLSecret = nil
		conditionUpdater.Remove(condition.NotificationBusInstanceReadyCondition)
	}

	return ctrl.Result{}, nil
}

// getNotificationsTransportURL - shared function to get notifications transport URL for templates
// notificationsURLSecret is the secret name containing the notifications transport URL, can be nil or empty
// fallbackTransportURL is the URL to use if notifications transport URL is not configured
// namespace is the namespace where the secret is located
// templateParameters is the map where the NotificationsTransportURL will be set
// Returns error if the secret cannot be retrieved or transport_url key is missing
func getNotificationsTransportURL(
	ctx context.Context,
	h *helper.Helper,
	notificationsURLSecret *string,
	fallbackTransportURL string,
	namespace string,
	templateParameters map[string]interface{},
) error {
	var notificationsTransportURL string
	if notificationsURLSecret != nil && *notificationsURLSecret != "" {
		notificationsURLSecretObj, _, err := secret.GetSecret(ctx, h, *notificationsURLSecret, namespace)
		if err != nil {
			return err
		}
		notificationURL, ok := notificationsURLSecretObj.Data["transport_url"]
		if !ok {
			return fmt.Errorf("transport_url %w in Notifications Transport Secret", util.ErrNotFound)
		}
		notificationsTransportURL = string(notificationURL)
		templateParameters["NotificationsTransportURL"] = notificationsTransportURL
	} else {
		// Fall back to main transport URL for notifications
		templateParameters["NotificationsTransportURL"] = fallbackTransportURL
	}
	return nil
}

// getInspectInterface returns the inspect interface from the object's annotations.
// Returns "inspector" if the annotation is absent or empty (backward compatible
// default for RHOSP18 and pre-annotation deployments).
func getInspectInterface(annotations map[string]string) string {
	if annotations != nil {
		if val := annotations[ironicv1.IronicInspectInterfaceAnnotation]; val != "" {
			return val
		}
	}
	return "inspector"
}
