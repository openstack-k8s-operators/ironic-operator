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

package main

import (
	"regexp"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/cache"
)

const (
	// openstackAllowedNamespacesEnvVar restricts the namespaces the operator
	// watches and reconciles to an admin-controlled list. This is part of
	// the CVE-2026-133354 fix: a tenant with namespace-scoped edit must not
	// be able to have the operator act on custom resources they create in a
	// namespace the admin did not opt in. The name is deliberately shared
	// across the openstack-k8s-operators family: openstack-operator can set
	// it uniformly on every service operator deployment (and later carry it
	// as a field on the OpenStack CR) instead of each operator inventing
	// its own variable.
	//
	// NOTE: the list must contain every namespace whose resources the
	// service consumes, most importantly the control-plane namespace
	// hosting the KeystoneAPI and MariaDB resources ironic depends on: a
	// list naming only other namespaces stops those watches as well.
	openstackAllowedNamespacesEnvVar = "OPENSTACK_ALLOWED_NAMESPACES" // #nosec G101
	// defaultAllowedNamespaces is used when the env var is unset or holds
	// no valid namespace name. It matches the control-plane namespace
	// enforced by the official CVE-2026-133354 mitigation policies.
	// Deployments using a different (e.g. versioned) control-plane
	// namespace must set the env var.
	defaultAllowedNamespaces = "openstack"
	// ironicConsolesNamespaceSuffix must match the console namespace suffix
	// derived in getConsoleNamespaceName (internal/controller/funcs.go).
	// The derived namespaces are included in the cache so the
	// graphical-console RBAC reconcile can read and write there.
	ironicConsolesNamespaceSuffix = "-ironic-consoles"
)

// namespaceNamePattern is the RFC 1123 label grammar Kubernetes namespace
// names must follow.
var namespaceNamePattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

const namespaceNameMaxLength = 63

// allowedNamespaceConfig parses the OPENSTACK_ALLOWED_NAMESPACES value into
// the controller-runtime cache namespace restriction and the list of
// entries that were discarded because they are not valid namespace names
// (so the caller can surface them). The value space is deliberately just a
// comma-separated list of namespaces: there is no sentinel that restores
// watching every namespace, because that is exactly the configuration
// CVE-2026-133354 is about. Values that do not parse to at least one valid
// namespace name fall back to the default control-plane namespace rather
// than widening the scope. The derived graphical-console namespace of every
// allowed namespace is added to the map because the operator reconciles
// Role/RoleBinding objects there when spec.graphicalConsoles is Enabled.
func allowedNamespaceConfig(raw string) (map[string]cache.Config, []string) {
	namespaces := map[string]cache.Config{}
	var dropped []string
	for _, namespace := range strings.Split(raw, ",") {
		if namespace = strings.TrimSpace(namespace); !validNamespaceName(namespace) {
			if namespace != "" {
				dropped = append(dropped, namespace)
			}
			continue
		}
		namespaces[namespace] = cache.Config{}
		namespaces[namespace+ironicConsolesNamespaceSuffix] = cache.Config{}
	}
	if len(namespaces) == 0 {
		namespaces[defaultAllowedNamespaces] = cache.Config{}
		namespaces[defaultAllowedNamespaces+ironicConsolesNamespaceSuffix] =
			cache.Config{}
	}
	return namespaces, dropped
}

// validNamespaceName reports whether name is a syntactically valid
// Kubernetes namespace name.
func validNamespaceName(name string) bool {
	return name != "" &&
		len(name) <= namespaceNameMaxLength &&
		namespaceNamePattern.MatchString(name)
}
