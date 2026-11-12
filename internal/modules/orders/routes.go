package orders

import (
	"net/http"

	"catalog-desk/internal/web/shared"
)

const orderReadPermission = "sales.orders:read"

func (c *Controller) RegisterRoutes(routes shared.Routes) {
	routes.Protected("GET /orders", orderReadPermission, c.List)
	routes.Protected("GET /orders/new", "sales.orders:create", c.New)
	routes.Protected("POST /orders", "sales.orders:create", c.Create)
	routes.Protected("GET /orders/{id}", orderReadPermission, c.Detail)
	routes.Protected("GET /orders/{id}/invoice", orderReadPermission, c.Invoice)
	for _, action := range []string{"items", "quantity", "confirm", "cancel"} {
		permission := "sales.orders:update"
		if action == "confirm" || action == "cancel" {
			permission = "sales.orders:" + action
		}
		routes.Protected(
			"POST /orders/{id}/"+action,
			permission,
			func(w http.ResponseWriter, r *http.Request) { r.SetPathValue("action", action); c.Action(w, r) },
		)
	}
	routes.Protected("POST /products/{id}/status", "catalog.products:update", c.ProductStatus)
}
