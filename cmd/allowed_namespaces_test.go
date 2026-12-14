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
	"strings"
	"testing"
)

func TestAllowedNamespaceConfig(t *testing.T) {
	const consoleSuffix = "-ironic-consoles"
	testCases := []struct {
		name              string
		envValue          string
		expectedNamespace []string
		expectedDropped   []string
	}{
		{
			name:              "unset falls back to the control-plane namespace",
			envValue:          "",
			expectedNamespace: []string{"openstack", "openstack" + consoleSuffix},
		},
		{
			name:              "whitespace-only falls back to the control-plane namespace",
			envValue:          "   ",
			expectedNamespace: []string{"openstack", "openstack" + consoleSuffix},
		},
		{
			name:              "single namespace adds its console namespace",
			envValue:          "openstack",
			expectedNamespace: []string{"openstack", "openstack" + consoleSuffix},
		},
		{
			name:     "multiple namespaces are split, trimmed and deduplicated",
			envValue: "openstack, openstack2 ,,openstack",
			expectedNamespace: []string{
				"openstack", "openstack" + consoleSuffix,
				"openstack2", "openstack2" + consoleSuffix,
			},
		},
		{
			name:     "versioned control-plane namespaces are supported",
			envValue: "openstack-18-0,openstack-dev",
			expectedNamespace: []string{
				"openstack-18-0", "openstack-18-0" + consoleSuffix,
				"openstack-dev", "openstack-dev" + consoleSuffix,
			},
		},
		{
			// CVE-2026-133354 regression guard: no value, not even a
			// wildcard, restores watching every namespace. An invalid
			// token can only narrow the scope, never widen it.
			name:              "wildcard is not a sentinel and falls back to the default",
			envValue:          "*",
			expectedNamespace: []string{"openstack", "openstack" + consoleSuffix},
			expectedDropped:   []string{"*"},
		},
		{
			name:              "a wildcard token among namespaces is ignored",
			envValue:          "openstack,*",
			expectedNamespace: []string{"openstack", "openstack" + consoleSuffix},
			expectedDropped:   []string{"*"},
		},
		{
			name:              "invalid namespace tokens are ignored",
			envValue:          "openstack,Bad_NS,UPPER,ns/1",
			expectedNamespace: []string{"openstack", "openstack" + consoleSuffix},
			expectedDropped:   []string{"Bad_NS", "UPPER", "ns/1"},
		},
		{
			name:              "only invalid tokens falls back to the default",
			envValue:          "Bad_NS,UPPER",
			expectedNamespace: []string{"openstack", "openstack" + consoleSuffix},
			expectedDropped:   []string{"Bad_NS", "UPPER"},
		},
		{
			name:              "overlong namespace tokens are ignored",
			envValue:          strings.Repeat("a", 64),
			expectedNamespace: []string{"openstack", "openstack" + consoleSuffix},
			expectedDropped:   []string{strings.Repeat("a", 64)},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			namespaces, dropped := allowedNamespaceConfig(tc.envValue)
			if namespaces == nil {
				t.Fatal("expected a namespace map, got nil")
			}
			if len(dropped) != len(tc.expectedDropped) {
				t.Errorf(
					"expected %d dropped entries %v, got %d %v",
					len(tc.expectedDropped), tc.expectedDropped,
					len(dropped), dropped,
				)
			}
			for i, entry := range tc.expectedDropped {
				if i >= len(dropped) || dropped[i] != entry {
					t.Errorf("expected dropped entry %q at position %d", entry, i)
				}
			}
			if len(namespaces) != len(tc.expectedNamespace) {
				t.Errorf(
					"expected %d namespaces %v, got %d %v",
					len(tc.expectedNamespace), tc.expectedNamespace,
					len(namespaces), namespaces,
				)
			}
			for _, namespace := range tc.expectedNamespace {
				if _, ok := namespaces[namespace]; !ok {
					t.Errorf("expected namespace %q to be watched", namespace)
				}
			}
		})
	}
}

func TestValidNamespaceName(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		expected bool
	}{
		{"simple name", "openstack", true},
		{"name with hyphens", "openstack-18-0", true},
		{"name with dot", "openstack-18.0", false},
		{"empty", "", false},
		{"leading hyphen", "-openstack", false},
		{"trailing hyphen", "openstack-", false},
		{"uppercase", "OpenStack", false},
		{"underscore", "open_stack", false},
		{"slash", "open/stack", false},
		{"wildcard", "*", false},
		{"maximum length", strings.Repeat("a", 63), true},
		{"too long", strings.Repeat("a", 64), false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := validNamespaceName(tc.input); got != tc.expected {
				t.Errorf("validNamespaceName(%q) = %t, expected %t",
					tc.input, got, tc.expected)
			}
		})
	}
}
