package workspace

import (
	"net/http"
)

func (a *Controller) Dashboard(w http.ResponseWriter, r *http.Request) {
	p, err := a.dashboardData(w, r)
	if err != nil {
		a.Fail(w, r, err)
		return
	}
	a.Render(w, r, p, 200)
}
