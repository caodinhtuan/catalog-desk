package security_test

import (
	"testing"

	"catalog-desk/internal/security"
)

func TestNamespacedPolicyCodes(t *testing.T) {
	for _, code := range []string{
		"workspace:read",
		"members:manage_admins",
		"members:manage_roles",
		"tasks:create",
		"notifications:mark_read",
		"reports:export_2026",
		"catalog.products:read",
		"catalog.customer_addresses:update",
		"catalog.products:*",
		"tasks:*",
	} {
		if !security.ValidPolicyCode(code) {
			t.Errorf("rejected policy %q", code)
		}
	}
	for _, code := range []string{
		"read",
		"tasks.create",
		"tasks:create:all",
		"tasks:",
		":read",
		"Tasks:read",
		"tasks:read write",
		"tasks:read/other",
		"catalog..products:read",
		"catalog.*:read",
	} {
		if security.ValidPolicyCode(code) {
			t.Errorf("accepted invalid policy %q", code)
		}
	}
}
