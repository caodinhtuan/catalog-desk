package workspace

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/web/shared"
)

func (a *Controller) Settings(w http.ResponseWriter, r *http.Request) {
	s, ok := r.Context().Value(shared.WorkspaceKey{}).(model.WorkspaceSettings)
	var err error
	if !ok {
		s, err = (repository.WorkspaceRepository{DB: a.DB, Cache: a.Cache}).Get(r.Context())
	}
	if err != nil {
		a.Fail(w, r, err)
		return
	}

	a.Render(
		w,
		r,
		shared.Page{
			Title: "Workspace settings",
			Kind:  "settings",
			Values: map[string]string{
				"name":                s.Name,
				"contact_email":       s.ContactEmail,
				"low_stock_threshold": strconv.FormatInt(s.LowStock, 10),
			},
			Errors: map[string]string{},
		},
		200,
	)
}
func (a *Controller) SettingsSave(w http.ResponseWriter, r *http.Request) {
	values := map[string]string{
		"name":                strings.TrimSpace(r.PostForm.Get("name")),
		"contact_email":       strings.TrimSpace(r.PostForm.Get("contact_email")),
		"low_stock_threshold": r.PostForm.Get("low_stock_threshold"),
	}
	errs := map[string]string{}
	if len([]rune(values["name"])) < 1 || len([]rune(values["name"])) > 80 {
		errs["name"] = "Enter a workspace name of 1–80 characters."
	}
	n, err := strconv.ParseInt(values["low_stock_threshold"], 10, 64)
	if err != nil || n < 0 || n > 1000000 {
		errs["low_stock_threshold"] = "Enter a whole number between 0 and 1,000,000."
	}
	if values["contact_email"] != "" {
		res, _ := shared.ResourceByName("customers")
		v := shared.ValidateFields(
			res,
			map[string]string{"email": values["contact_email"], "full_name": "Contact", "status": "active"},
		)
		if v["email"] != "" {
			errs["contact_email"] = v["email"]
		}
	}
	if len(errs) > 0 {
		a.Render(w, r, shared.Page{Title: "Workspace settings", Kind: "settings", Values: values, Errors: errs}, 422)
		return
	}
	if err = (repository.WorkspaceRepository{DB: a.DB, Cache: a.Cache}).Save(
		r.Context(),
		model.WorkspaceSettings{Name: values["name"], ContactEmail: values["contact_email"], LowStock: n},
	); err != nil {
		if shared.ScopedFailure(w, r, err) {
			return
		}
		a.Fail(w, r, err)
		return
	}
	shared.Redirect(w, r, "/settings", "saved")
}

func (a *Controller) dashboardData(w http.ResponseWriter, r *http.Request) (shared.Page, error) {
	p := shared.Page{Title: "Overview", Kind: "dashboard"}
	data, err := (repository.DashboardRepository{DB: a.DB}).Get(r.Context())
	if err != nil {
		return p, err
	}
	products, customers, orders, units, low := data.Products, data.Customers, data.DraftOrders, data.Units, data.Low
	p.Metrics = []shared.Metric{
		{
			Label:       "Total products",
			Value:       shared.Money(products),
			Description: "Across your entire catalog",
			Icon:        "products",
		},
		{Label: "Customers", Value: shared.Money(customers), Description: "Customer relationships", Icon: "users"},
		{
			Label:       "Draft orders",
			Value:       shared.Money(orders),
			Description: "Ready for your team's review",
			Icon:        "orders",
		},
		{
			Label:       "Available stock",
			Value:       shared.Money(units),
			Description: fmt.Sprintf("%d balances need attention", low),
			Icon:        "inventory",
		},
	}
	u := shared.CurrentUser(r)
	intents := []string{"catalog.products:read", "catalog.customers:read", "sales.orders:read", "inventory.stock:read"}
	visible := p.Metrics[:0]
	for i, metric := range p.Metrics {
		if u != nil && u.HasPermission(intents[i]) {
			visible = append(visible, metric)
		}
	}
	p.Metrics = visible
	p.Recent, p.Rows = data.Recent, data.LowStock
	return p, nil
}
