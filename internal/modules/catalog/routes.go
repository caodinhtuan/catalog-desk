package catalog

import (
	"net/http"

	"catalog-desk/internal/web/shared"
)

func (c *Controller) RegisterRoutes(routes shared.Routes) {
	// Concrete resource paths avoid overlapping wildcards with order routes.
	for _, res := range shared.Resources {
		registerResource := func(method, suffix, permission string, handler http.HandlerFunc) {
			routes.Protected(
				method+" /"+res.Name+suffix, permission, func(w http.ResponseWriter, r *http.Request) {
					r.SetPathValue("resource", res.Name)
					handler(w, r)
				},
			)
		}
		registerResource("GET", "", catalogResourcePrefix+res.Name+":read", c.List)
		registerResource("GET", "/new", catalogResourcePrefix+res.Name+":create", c.NewForm)
		registerResource("POST", "", catalogResourcePrefix+res.Name+":create", c.Create)
		registerResource("GET", "/{id}", catalogResourcePrefix+res.Name+":read", c.Detail)
		registerResource("GET", "/{id}/edit", catalogResourcePrefix+res.Name+":update", c.Edit)
		registerResource("POST", "/{id}", catalogResourcePrefix+res.Name+":update", c.Update)
		registerResource("POST", "/{id}/delete", catalogResourcePrefix+res.Name+":delete", c.Delete)
	}
}

const catalogResourcePrefix = "catalog."
