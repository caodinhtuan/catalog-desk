package inventory

import "catalog-desk/internal/web/shared"

func (c *Controller) RegisterRoutes(routes shared.Routes) {
	routes.Protected("GET /inventory", "inventory.stock:read", c.List)
	routes.Protected("POST /inventory", "inventory.stock:adjust", c.Adjust)
}
