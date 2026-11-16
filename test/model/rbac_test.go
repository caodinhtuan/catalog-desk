package model_test

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"catalog-desk/internal/model"
)

func TestPermissionIndexPreservesMutableProjectionSemantics(t *testing.T) {
	role := model.Role{}
	source := []string{"products:read", "products:update", "products:read"}
	role.SetPermissions(source)
	source[0] = "changed"
	if !role.Can("products:read") || role.Can("products:delete") {
		t.Fatal("incorrect exact grant lookup")
	}
	roleClone := role
	roleClone.SetPermissions([]string{"products:delete"})
	if role.Can("products:delete") || !roleClone.Can("products:delete") {
		t.Fatal("value copy changed original index")
	}
	role.Permissions[1] = "products:delete"
	if role.Can("products:update") || !role.Can("products:delete") {
		t.Fatal("in-place revoke left stale lookup")
	}
	role.Permissions = []string{"products:archive"}
	if role.Can("products:read") || !role.Can("products:archive") {
		t.Fatal("replacement left stale lookup")
	}
	role.SetPermissions(nil)
	if role.Can("products:archive") {
		t.Fatal("empty grants allowed")
	}
}

func TestAuthorizationRebuildAndJSONRoundTrip(t *testing.T) {
	u := model.User{
		ID: 1, Active: true, AuthorizationMode: "granular", Bindings: map[string]model.ResourcePermission{
			"catalog.products:update": {Resource: "catalog.products", Action: "update", Permission: "custom:edit"},
		}, Roles: []model.Role{
			{Code: "editor", Name: "Editor", Permissions: []string{"custom:edit"}},
			{Code: "reader", Name: "Reader", Permissions: []string{"catalog.products:*"}},
		},
	}
	for range 2 {
		u.RebuildAuthorization()
	}
	if len(u.RoleCodes) != 2 || len(u.Permissions) != 2 || u.RoleName != "Editor, Reader" {
		t.Fatal("rebuild accumulated derived fields")
	}
	if !u.Allows("catalog.products:update") || u.Allows("unknown:read") {
		t.Fatal("binding/wildcard semantics changed")
	}
	assertAuthorizationJSONProjection(t, u)
	assertAuthorizationConcurrentReads(t, u)
	assertRevokedAuthorizationIsCleared(t, u)
}

func assertAuthorizationJSONProjection(t *testing.T, u model.User) {
	t.Helper()
	data, err := json.Marshal(u)
	if err != nil {
		t.Fatal(err)
	}
	var decoded model.User
	if err = json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.Allows("catalog.products:update") {
		t.Fatal("unindexed JSON projection denied")
	}
}

func assertAuthorizationConcurrentReads(t *testing.T, u model.User) {
	t.Helper()
	u.RebuildAuthorization()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(
			func() {
				for range 1000 {
					if !u.Allows("catalog.products:update") {
						t.Error("concurrent read denied")
					}
				}
			},
		)
	}
	wg.Wait()
}

func assertRevokedAuthorizationIsCleared(t *testing.T, u model.User) {
	t.Helper()
	u.Active = false
	if u.Can("custom:edit") || u.Allows("catalog.products:update") {
		t.Fatal("inactive user allowed")
	}
	u.Roles = nil
	u.RebuildAuthorization()
	if u.Can("custom:edit") || len(u.RoleCodes) != 0 || u.RoleName != "" {
		t.Fatal("rebuild retained revoked roles")
	}
}

func BenchmarkRolePermissionLookup(b *testing.B) {
	for _, size := range []int{10, 100, 1000} {
		b.Run(fmt.Sprintf("grants=%d", size), func(b *testing.B) { benchmarkPermissionLookupSize(b, size) })
	}
}

func benchmarkPermissionLookupSize(b *testing.B, size int) {
	b.Helper()
	codes := make([]string, size)
	for i := range codes {
		codes[i] = fmt.Sprintf("resource:action_%d", i)
	}
	for _, indexed := range []bool{false, true} {
		benchmarkPermissionLookupMode(b, size, codes, indexed)
	}
}

func benchmarkPermissionLookupMode(b *testing.B, size int, codes []string, indexed bool) {
	b.Helper()
	role := model.Role{Permissions: codes}
	if indexed {
		role.SetPermissions(codes)
	}
	for _, requested := range []string{codes[size-1], "missing:permission"} {
		name := fmt.Sprintf("indexed=%t/hit=%t", indexed, requested != "missing:permission")
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = role.Can(requested)
			}
		})
	}
}

func TestPublicPermissionGateResolvesBindingWildcardAndCustomCodes(t *testing.T) {
	u := model.User{
		ID: 1, Active: true, AuthorizationMode: "granular", Bindings: map[string]model.ResourcePermission{
			"catalog.products:delete": {Resource: "catalog.products", Action: "delete", Permission: "custom:remove"},
		}, Roles: []model.Role{{Permissions: []string{"catalog.products:*", "custom:export"}}},
	}
	u.RebuildAuthorization()
	if !u.HasPermission("catalog.products:delete") || !u.HasPermission("custom:export") ||
		u.HasPermission("catalog.categories:delete") {
		t.Fatal("public gate mismatch")
	}
	delete(u.Bindings, "catalog.products:delete")
	if u.HasPermission("catalog.products:delete") {
		t.Fatal("missing binding allowed wildcard action")
	}
	u.Active = false
	if u.HasPermission("custom:export") {
		t.Fatal("inactive user allowed")
	}
}
