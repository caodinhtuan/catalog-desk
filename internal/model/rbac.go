package model

import (
	"slices"
	"strings"
)

// Permission is a database-managed permission definition. Roles counts its assignments.
type Permission struct {
	Code, Name, Description, Group string
	System                         bool
	Roles                          int
}

// Role retains grant provenance. Members counts assigned users.
// The private index is read-only after construction and safe to copy with Role.
type Role struct {
	Code, Name, Description string
	Permissions             []string

	System          bool
	Members         int
	permissionIndex permissionIndex
}

type RolePermission struct{ RoleCode, PermissionCode string }

// Index positions let a hit verify the current exported slice before allowing.
// A replaced/reordered/edited slice cannot leave a stale cached allow behind.
type permissionIndex map[string]int

func indexPermissions(codes []string) permissionIndex {
	index := make(permissionIndex, len(codes))
	for i, code := range codes {
		index[code] = i
	}
	return index
}
func (index permissionIndex) contains(codes []string, code string) bool {
	if i, ok := index[code]; ok && i < len(codes) && codes[i] == code {
		return true
	}
	// Literal/JSON models and caller edits retain the original exact-match semantics.
	return slices.Contains(codes, code)
}

// SetPermissions owns a copy and rebuilds the lookup index. Call before publishing
// the role to readers; concurrent mutation of model fields is unsupported.
func (r *Role) SetPermissions(codes []string) {
	r.Permissions = slices.Clone(codes)
	r.permissionIndex = indexPermissions(r.Permissions)
}

// Can checks an exact stored grant; wildcard/action resolution belongs to User.Allows.
func (r *Role) Can(permission string) bool {
	return r != nil && r.permissionIndex.contains(r.Permissions, permission)
}

// RebuildAuthorization replaces derived metadata from Roles, preserving each
// role's grant provenance. Both DB and Redis snapshots use this boundary.
func (u *User) RebuildAuthorization() {
	u.Roles = slices.Clone(u.Roles)
	u.RoleCodes = nil
	u.Permissions = nil
	names := make([]string, 0, len(u.Roles))
	for i := range u.Roles {
		role := &u.Roles[i]
		role.SetPermissions(role.Permissions)
		u.RoleCodes = append(u.RoleCodes, role.Code)
		names = append(names, role.Name)
		u.Permissions = append(u.Permissions, role.Permissions...)
	}
	slices.Sort(u.Permissions)
	u.Permissions = slices.Compact(u.Permissions)
	u.permissionIndex = indexPermissions(u.Permissions)
	u.RoleName = strings.Join(names, ", ")
}
