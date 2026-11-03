package shared

import (
	"sort"
	"strings"

	"catalog-desk/internal/model"
)

type PermissionChoice struct {
	Code, Name       string
	Selected, Locked bool
}
type PermissionGroup struct {
	Resource, Title    string
	Permissions        []PermissionChoice
	Selected, Editable int
}

// Group from catalog data, not a fixed list of permission codes/resources.
func permissionGroups(permissions []model.Permission, role model.Role) []PermissionGroup {
	grouped := map[string]*PermissionGroup{}
	for _, permission := range permissions {
		resource, _, namespaced := strings.Cut(permission.Code, ":")
		title := permission.Group
		if !namespaced {
			resource = "legacy"
			title = "General access"
		}
		group := grouped[resource]
		if group == nil {
			group = &PermissionGroup{Resource: resource, Title: title}
			grouped[resource] = group
		}
		locked := role.Code == "admin" &&
			(permission.Code == "read" || permission.Code == "profile" ||
				permission.Code == "manage" || permission.Code == "admin")
		selected := locked || role.Can(permission.Code)
		group.Permissions = append(
			group.Permissions,
			PermissionChoice{Code: permission.Code, Name: permission.Name, Selected: selected, Locked: locked},
		)
		if selected {
			group.Selected++
		}
		if !locked {
			group.Editable++
		}
	}
	groups := make([]PermissionGroup, 0, len(grouped))
	for _, group := range grouped {
		sort.Slice(
			group.Permissions,
			func(i, j int) bool { return group.Permissions[i].Code < group.Permissions[j].Code },
		)
		groups = append(groups, *group)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Resource < groups[j].Resource })
	return groups
}
