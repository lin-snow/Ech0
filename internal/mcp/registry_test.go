// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package mcp

import (
	"context"
	"testing"
)

func TestLookupResourceWithQueryString(t *testing.T) {
	reg := NewRegistry()
	reg.RegisterResource(ResourceDefinition{URI: "ech0://posts/recent", Name: "recent_posts"},
		func(context.Context, string) (*ResourceReadResult, error) { return nil, nil }, "exact")
	reg.RegisterResourceTemplate(ResourceTemplateDefinition{URITemplate: "ech0://posts/{id}", Name: "post"},
		func(context.Context, string) (*ResourceReadResult, error) { return nil, nil }, "template")

	for uri, want := range map[string]string{
		"ech0://posts/recent":         "exact",
		"ech0://posts/recent?limit=5": "exact",
		"ech0://posts/recent?limit=1": "exact",
		"ech0://posts/01J8XYZ":        "template",
	} {
		binding, ok := reg.LookupResource(uri)
		if !ok {
			t.Fatalf("%s: not found", uri)
		}
		if len(binding.Scopes) != 1 || binding.Scopes[0] != want {
			t.Errorf("%s: matched %v, want %s", uri, binding.Scopes, want)
		}
	}
	if _, ok := reg.LookupResource("ech0://nothing"); ok {
		t.Error("ech0://nothing matched a resource")
	}
}
