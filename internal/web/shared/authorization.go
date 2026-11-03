package shared

import (
	"strings"

	"catalog-desk/internal/model"
)

func (p Page) CatalogCan(action string) bool {
	return p.Can("catalog." + p.Resource.Name + ":" + action)
}
func (p Page) AdminCan(intent string) bool { return p.Can("identity.rbac:manage") && p.Can(intent) }
func (p Page) OrderCan(action string) bool { return p.Order != nil && p.Can("sales.orders:"+action) }
func (p Page) LineCan(action string, id int64) bool {
	if p.Order == nil || id < 1 {
		return false
	}
	switch action {
	case "update":
		return p.Can("sales.orders:update")
	case "product":
		return p.Can("catalog.products:update")
	}
	return false
}

func (p Page) HasLineActions() bool {
	for _, line := range p.Lines {
		if p.LineCan("update", line.ProductID) && p.LineCan("product", line.ProductID) {
			return true
		}
	}
	return false
}
func (p Page) HasQuantityEdits() bool {
	if p.Order == nil || p.Order.Status != "draft" {
		return false
	}
	for _, line := range p.Lines {
		if line.Status == "active" && p.LineCan("update", line.ProductID) {
			return true
		}
	}
	return false
}
func (p Page) Landing() string {
	for _, choice := range []struct{ Intent, URL string }{
		{"workspace.dashboard:read", "/"},
		{"catalog.products:read", "/products"},
		{"sales.orders:read", "/orders"},
		{"inventory.stock:read", "/inventory"},
		{"catalog.categories:read", "/categories"},
		{"catalog.brands:read", "/brands"},
		{"catalog.tags:read", "/tags"},
		{"catalog.customers:read", "/customers"},
		{"catalog.customer_addresses:read", "/customer_addresses"},
		{"catalog.warehouses:read", "/warehouses"},
		{"identity.users:read", "/users"},
		{"identity.permissions:read", "/permissions"},
		{"identity.rbac:manage", "/authorization"},
		{"workspace.settings:read", "/settings"},
		{"identity.profile:read", "/profile"},
	} {
		if p.Can(choice.Intent) {
			return choice.URL
		}
	}
	return "/access"
}

func (p Page) AdminFormCan(resource string) bool {
	action := "update"
	if p.ID == "" {
		action = "create"
	}
	return p.AdminCan(resource + ":" + action)
}

type EffectiveAction struct{ Intent, Sources string }

func effectiveRoleActions(role model.Role, actor *model.User) []EffectiveAction {
	if actor == nil {
		return nil
	}
	u := model.User{
		ID:                actor.ID,
		Active:            true,
		AuthorizationMode: actor.AuthorizationMode,
		Bindings:          actor.Bindings,
		Roles:             []model.Role{role},
		Permissions:       role.Permissions,
	}
	var out []EffectiveAction
	for _, intent := range model.RegisteredActions() {
		if !u.HasPermission(intent) {
			continue
		}
		binding := u.Bindings[intent]
		codes := []string{binding.Permission, binding.Resource + ":*"}
		if u.AuthorizationMode == "compatibility" {
			codes = append(codes, binding.Legacy)
		}
		var sources []string
		for _, code := range codes {
			if role.Can(code) {
				sources = append(sources, code)
			}
		}
		out = append(out, EffectiveAction{intent, strings.Join(sources, ", ")})
	}
	return out
}

// ReadURL keeps back/cancel links within the account's readable pages.
func (p Page) ReadURL(intent, target string) string {
	if p.Can(intent) {
		return target
	}
	return p.Landing()
}
