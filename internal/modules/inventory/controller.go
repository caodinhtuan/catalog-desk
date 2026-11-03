package inventory

import (
	"net/http"
	"net/url"
	"strconv"

	"catalog-desk/internal/web/shared"
)

func (c *Controller) List(w http.ResponseWriter, r *http.Request) { c.inventoryPage(w, r, "", 200) }
func (c *Controller) inventoryPage(w http.ResponseWriter, r *http.Request, message string, status int) {
	values := r.URL.Query()
	if r.Method == http.MethodPost {
		values = r.PostForm
	}
	filters := map[string]int64{}
	for _, name := range []string{"warehouse_id", "product_id"} {
		raw := values.Get(name)
		if raw == "" {
			continue
		}
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 1 {
			if r.Method == http.MethodGet {
				shared.RenderError(w, r, http.StatusBadRequest)
				return
			}
			id = -1 // Invalid POST selection must not broaden the table to all balances.
		}
		filters[name] = id
	}
	p := shared.Page{
		Title:   "Inventory",
		Kind:    "inventory",
		Error:   message,
		Options: map[string][]shared.Option{},
		Values:  map[string]string{"key": shared.Token()},
	}
	for _, key := range []string{"warehouse_id", "product_id"} {
		p.Values[key] = values.Get(key)
	}
	for _, key := range []string{"warehouses", "products"} {
		options, err := c.Options(r.Context(), key)
		if err != nil {
			c.Fail(w, r, err)
			return
		}
		p.Options[key] = options
	}
	u := shared.CurrentUser(r)
	if u.HasPermission("inventory.stock:adjust") {
		p.AdjustmentOptions = p.Options
	}
	if r.Method == "POST" {
		for _, key := range []string{"warehouse_id", "product_id", "delta", "key"} {
			p.Values[key] = r.PostForm.Get(key)
		}
	}
	var err error
	p.Rows, err = (Repository{DB: c.DB}).List(r.Context(), filters["warehouse_id"], filters["product_id"])
	if err != nil {
		c.Fail(w, r, err)
		return
	}

	c.Render(w, r, p, status)
}
func (c *Controller) Adjust(w http.ResponseWriter, r *http.Request) {
	err := (Service{DB: c.DB}).Adjust(
		r.Context(),
		shared.IntForm(r, "warehouse_id"),
		shared.IntForm(r, "product_id"),
		shared.IntForm(r, "delta"),
		r.PostForm.Get("key"),
	)
	if shared.ScopedFailure(w, r, err) {
		return
	}
	if err != nil {
		c.inventoryPage(w, r, c.UserError(r, err), 422)
		return
	}
	query := url.Values{
		"notice":       {"adjusted"},
		"warehouse_id": {r.PostForm.Get("warehouse_id")},
		"product_id":   {r.PostForm.Get("product_id")},
	}
	http.Redirect(w, r, "/inventory?"+query.Encode(), http.StatusSeeOther)
}
