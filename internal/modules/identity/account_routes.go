package identity

import "catalog-desk/internal/web/shared"

func (c *Controller) registerAccountRoutes(routes shared.Routes) {
	routes.Public("GET /register", c.RegisterForm)
	routes.Public("POST /register", c.Register)
	routes.Public("GET /login", c.LoginForm)
	routes.Public("POST /login", c.Login)
	routes.Public("POST /preferences", c.PreferencesSave)
	routes.Protected("GET /access", "", c.Access)
	routes.Protected("POST /logout", "", c.Logout)
	routes.Protected("GET /profile", "identity.profile:read", c.Profile)
	routes.Protected("POST /profile", "identity.profile:update", c.ProfileSave)
	routes.Protected("GET /users", "identity.users:read", c.Users)
	routes.Protected("GET /users/new", "identity.users:create", c.UserNew)
	routes.Protected("POST /users", "identity.users:create", c.UserSave)
	routes.Protected("GET /users/{id}", "identity.users:update", c.UserEdit)
	routes.Protected("POST /users/{id}", "identity.users:update", c.UserSave)
}
