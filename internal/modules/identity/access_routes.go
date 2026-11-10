package identity

import "catalog-desk/internal/web/shared"

func (c *Controller) registerAccessRoutes(routes shared.Routes) {
	routes.Protected("GET /authorization", manageRBACPermission, c.Authorization)
	routes.Protected("POST /authorization/bindings", manageRBACPermission, c.SaveBinding)
	routes.Protected("POST /authorization/cutover", manageRBACPermission, c.Cutover)
	routes.Protected("GET /permissions", "identity.permissions:read", c.PermissionsList)
	routes.Protected("GET /permissions/new", "identity.permissions:create", c.PermissionForm)
	routes.Protected("GET /permissions/{code}/edit", "identity.permissions:update", c.PermissionForm)
	routes.Protected("POST /permissions", "identity.permissions:create", c.PermissionSave)
	routes.Protected("POST /permissions/{code}", "identity.permissions:update", c.PermissionSave)
	routes.Protected("POST /permissions/{code}/delete", "identity.permissions:delete", c.PermissionDelete)
	routes.Protected("GET /roles/new", "identity.roles:create", c.RoleForm)
	routes.Protected("GET /roles/{code}/edit", "identity.roles:update", c.RoleForm)
	routes.Protected("POST /roles", "identity.roles:create", c.RoleSave)
	routes.Protected("POST /roles/{code}", "identity.roles:update", c.RoleSave)
	routes.Protected("POST /roles/{code}/delete", "identity.roles:delete", c.RoleDelete)
}

const manageRBACPermission = "identity.rbac:manage"
