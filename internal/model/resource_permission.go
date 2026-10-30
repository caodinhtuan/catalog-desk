package model

import (
	"slices"
	"strings"
)

// Registry describes executable actions, not the database permission catalog.
var resourceActions = map[string][]string{
	"catalog.products":           {"read", "create", "update", "delete"},
	"catalog.categories":         {"read", "create", "update", "delete"},
	"catalog.brands":             {"read", "create", "update", "delete"},
	"catalog.tags":               {"read", "create", "update", "delete"},
	"catalog.customers":          {"read", "create", "update", "delete"},
	"catalog.customer_addresses": {"read", "create", "update", "delete"},
	"catalog.warehouses":         {"read", "create", "update", "delete"},
	"sales.orders":               {"read", "create", "update", "confirm", "cancel"},
	"inventory.stock":            {"read", "adjust"},
	"workspace.dashboard":        {"read"}, "workspace.settings": {"read", "update"},
	"identity.profile":     {"read", "update"},
	"identity.users":       {"read", "create", "update", "manage_roles", "manage_admins"},
	"identity.roles":       {"read", "create", "update", "delete"},
	"identity.permissions": {"read", "create", "update", "delete"},
	"identity.rbac":        {"manage"},
}

func RegisteredAction(code string) bool {
	resource, action, ok := strings.Cut(code, ":")
	return ok && slices.Contains(resourceActions[resource], action)
}
func RegisteredResource(resource string) bool { _, ok := resourceActions[resource]; return ok }
func RegisteredActions() []string {
	var out []string
	for resource, actions := range resourceActions {
		for _, action := range actions {
			out = append(out, resource+":"+action)
		}
	}
	slices.Sort(out)
	return out
}

type ResourcePermission struct {
	Resource, Action, Permission, Legacy string
}

func (b ResourcePermission) Intent() string { return b.Resource + ":" + b.Action }
func (u *User) matchingGrants(intent string) []string {
	if u == nil || !u.Active || (u.AuthorizationMode != "compatibility" && u.AuthorizationMode != "granular") || !RegisteredAction(intent) {
		return nil
	}
	binding, ok := u.Bindings[intent]
	if !ok || binding.Permission == "" {
		return nil
	}
	grants := []string{binding.Permission, binding.Resource + ":*"}
	if u.AuthorizationMode == "compatibility" {
		grants = append(grants, binding.Legacy)
	}
	return grants
}
