package shared

import "net/http"

// Routes keeps public and permission-protected registration explicit in each group.
type Routes struct {
	mux     *http.ServeMux
	require func(string, http.HandlerFunc) http.HandlerFunc
}

func NewRoutes(mux *http.ServeMux, require func(string, http.HandlerFunc) http.HandlerFunc) Routes {
	return Routes{mux: mux, require: require}
}
func (r Routes) Public(pattern string, handler http.HandlerFunc) { r.mux.HandleFunc(pattern, handler) }
func (r Routes) Protected(pattern, permission string, handler http.HandlerFunc) {
	r.mux.HandleFunc(pattern, r.require(permission, handler))
}
