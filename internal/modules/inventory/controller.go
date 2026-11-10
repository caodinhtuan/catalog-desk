package inventory

import (
	"net/http"
	"net/url"
	"strconv"

	"catalog-desk/internal/repository"
	"catalog-desk/internal/web/shared"
)

func (c *Controller) List(w http.ResponseWriter, r *http.Request) { c.inventoryPage(w, r, "", 200) }
func (c *Controller) inventoryPage(w http.ResponseWriter, r *http.Request, message string, status int) {
	values := r.URL.Query()
	if r.Method == http.MethodPost {
		values = r.PostForm
	}
	filters, valid := inventoryFilters(values, r.Method)
	if !valid {
		shared.RenderError(w, r, http.StatusBadRequest)
		return
	}
	page, pageSize := shared.Pagination(r)
	if r.Method == http.MethodPost {
		page = 1
		size, _ := strconv.Atoi(values.Get("page_size"))
		pageSize = repository.PageSize(size)
	}
	p := shared.Page{
		LookupIntent: "inventory.stock:adjust",
		Title:        "Inventory",
		Kind:         "inventory",
		Error:        message,
		Options:      map[string][]shared.Option{},
		Values:       map[string]string{"key": shared.Token()},
	}
	p.PageNumber, p.PageSize = page, pageSize
	p.PaginationFilters = map[string]string{}
	p.Values["page_size"] = strconv.Itoa(pageSize)
	for _, key := range []string{"warehouse_id", "product_id"} {
		p.Values[key] = values.Get(key)
		p.PaginationFilters[key] = values.Get(key)
	}
	for _, key := range []string{"warehouses", "products"} {
		options, err := c.BoundedOptions(
			r.Context(),
			key,
			[]string{values.Get(map[string]string{"warehouses": "warehouse_id", "products": "product_id"}[key])},
			0,
			false,
		)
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
	shared.InitSort(&p, r, SortColumns())
	var err error
	p.Rows, err = (Repository{DB: c.DB}).List(
		r.Context(),
		filters["warehouse_id"],
		filters["product_id"],
		page,
		pageSize,
		p.Sorting,
	)
	if err != nil {
		c.Fail(w, r, err)
		return
	}

	p.Total, err = (Repository{DB: c.DB}).Count(r.Context(), filters["warehouse_id"], filters["product_id"])
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	paginateInventory(&p, page, pageSize)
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
	size, _ := strconv.Atoi(r.PostForm.Get("page_size"))
	query := url.Values{
		"page_size":    {strconv.Itoa(repository.PageSize(size))},
		"notice":       {"adjusted"},
		"warehouse_id": {r.PostForm.Get("warehouse_id")},
		"product_id":   {r.PostForm.Get("product_id")},
	}
	sort := repository.ParseSort(r.PostForm.Get("sort"), r.PostForm.Get("direction"), SortColumns())
	if sort.Column != "" {
		query.Set("sort", sort.Column)
		query.Set("direction", sort.Direction)
	}
	http.Redirect(w, r, "/inventory?"+query.Encode(), http.StatusSeeOther)
}

func inventoryFilters(values url.Values, method string) (map[string]int64, bool) {
	filters := map[string]int64{}
	for _, name := range []string{"warehouse_id", "product_id"} {
		raw := values.Get(name)
		if raw == "" {
			continue
		}
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 1 {
			if method == http.MethodGet {
				return nil, false
			}
			id = -1 // Invalid POST selection must not broaden the table to all balances.
		}
		filters[name] = id
	}
	return filters, true
}

func paginateInventory(p *shared.Page, page, pageSize int) {
	p.Start = (page-1)*pageSize + 1
	p.End = (page-1)*pageSize + min(len(p.Rows), pageSize)
	if len(p.Rows) == 0 {
		p.Start = 0
		p.End = 0
	}

	if page > 1 {
		p.Previous = page - 1
	}
	if len(p.Rows) > pageSize {
		p.Rows = p.Rows[:pageSize]
		p.Next = page + 1
	}

}
