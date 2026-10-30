package workspace

import "catalog-desk/internal/web/shared"

func (a *Controller) RegisterRoutes(routes shared.Routes) {
	routes.Protected("GET /{$}", "workspace.dashboard:read", a.Dashboard)
	routes.Protected("GET /settings", "workspace.settings:read", a.Settings)
	routes.Protected("POST /settings", "workspace.settings:update", a.SettingsSave)
}
