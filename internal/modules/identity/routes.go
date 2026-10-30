package identity

import "catalog-desk/internal/web/shared"

// RegisterRoutes mounts identity, account and RBAC endpoints.
func (c *Controller) RegisterRoutes(routes shared.Routes) {
	c.registerAccountRoutes(routes)
	c.registerAccessRoutes(routes)
}
