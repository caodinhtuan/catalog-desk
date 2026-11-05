package orders

import (
	"net/http"
	"strconv"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/web/shared"
)

func (c *Controller) List(w http.ResponseWriter, r *http.Request) {
	page, pageSize := shared.Pagination(r)
	records, err := (Repository{DB: c.DB}).List(r.Context(), page, pageSize)
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	p := shared.Page{Title: "Orders", Kind: "orders", Rows: records, PageNumber: page, PageSize: pageSize}
	if page > 1 {
		p.Previous = page - 1
	}
	if len(records) > pageSize {
		p.Rows = records[:pageSize]
		p.Next = page + 1
	}
	c.Render(w, r, p, 200)
}
func (c *Controller) New(w http.ResponseWriter, r *http.Request) { c.orderForm(w, r, "", 200) }
func (c *Controller) orderForm(w http.ResponseWriter, r *http.Request, message string, status int) {
	p := shared.Page{
		Title:   "New order",
		Kind:    "order-new",
		Error:   message,
		Options: map[string][]shared.Option{},
		Values:  map[string]string{},
	}
	for _, name := range []string{"customers", "warehouses", "customer_addresses"} {
		opts, err := c.Options(r.Context(), name)
		if err != nil {
			c.Fail(w, r, err)
			return
		}
		p.Options[name] = opts
	}
	for _, key := range []string{"customer_id", "warehouse_id", "address_id"} {
		p.Values[key] = r.PostForm.Get(key)
	}
	c.Render(w, r, p, status)
}
func (c *Controller) Create(w http.ResponseWriter, r *http.Request) {
	id, err := (Service{DB: c.DB}).CreateDraft(
		r.Context(),
		model.Draft{
			CustomerID:  shared.IntForm(r, "customer_id"),
			WarehouseID: shared.IntForm(r, "warehouse_id"),
			AddressID:   shared.IntForm(r, "address_id"),
		},
	)
	if shared.ScopedFailure(w, r, err) {
		return
	}
	if err != nil {
		c.orderForm(w, r, c.UserError(r, err), 422)
		return
	}
	shared.Redirect(w, r, "/orders/"+strconv.FormatInt(id, 10), "saved")
}
func (c *Controller) Detail(w http.ResponseWriter, r *http.Request) { c.orderPage(w, r, "", 200) }
func (c *Controller) orderPage(w http.ResponseWriter, r *http.Request, message string, status int) {
	id, err := shared.RequestID(r)
	if err != nil {
		shared.RenderError(w, r, http.StatusNotFound)
		return
	}
	o, err := (Repository{DB: c.DB}).Get(r.Context(), id)
	if shared.ScopedFailure(w, r, err) {
		return
	}
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	p := shared.Page{
		Title:   "Order #" + strconv.FormatInt(id, 10),
		Kind:    "order",
		Order:   &o,
		Error:   message,
		Options: map[string][]shared.Option{},
		Values:  map[string]string{},
	}
	if r.PathValue("action") == "quantity" && message != "" && o.Status == "draft" {
		p.QuantityEdit = shared.QuantityEdit{
			ProductID: shared.IntForm(r, "product_id"),
			Value:     r.PostForm.Get("quantity"),
			Error:     message,
		}
		p.Error = ""
	} else {
		for _, key := range []string{"product_id", "quantity"} {
			p.Values[key] = r.PostForm.Get(key)
		}
	}
	if r.PathValue("action") == "product" && message != "" {
		p.Values["edit_product_id"] = r.PostForm.Get("product_id")
		p.Values["edit_status"] = r.PostForm.Get("status")
		p.Values["edit_quantity"] = r.PostForm.Get("quantity")
	}
	opts, err := (repository.CatalogOptions{DB: c.DB, Cache: c.Cache}).ActiveProducts(
		repository.WithRecordPermission(
			r.Context(),
			"sales.orders:update",
		),
	)
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	p.Options["products"] = opts
	p.Lines, err = (Repository{DB: c.DB}).Items(r.Context(), id)
	if err != nil {
		c.Fail(w, r, err)
		return
	}

	c.Render(w, r, p, status)
}
func (c *Controller) Action(w http.ResponseWriter, r *http.Request) {
	id, err := shared.RequestID(r)
	if err != nil {
		shared.RenderError(w, r, http.StatusNotFound)
		return
	}
	svc := Service{DB: c.DB}
	notice := "saved"
	switch r.PathValue("action") {
	case "items":
		err = svc.SetItem(r.Context(), id, shared.IntForm(r, "product_id"), shared.IntForm(r, "quantity"))
	case "quantity":
		err = svc.UpdateItemQuantity(r.Context(), id, shared.IntForm(r, "product_id"), shared.IntForm(r, "quantity"))
	case "confirm":
		err = svc.Transition(r.Context(), id, "confirmed")
		notice = "confirmed"
	case "cancel":
		err = svc.Transition(r.Context(), id, "cancelled")
		notice = "cancelled"
	default:
		shared.RenderError(w, r, http.StatusNotFound)
		return
	}
	if shared.ScopedFailure(w, r, err) {
		return
	}
	if err != nil {
		c.orderPage(w, r, c.UserError(r, err), 422)
		return
	}
	shared.Redirect(w, r, "/orders/"+strconv.FormatInt(id, 10), notice)
}

func (c *Controller) ProductStatus(w http.ResponseWriter, r *http.Request) {
	productID, err := shared.RequestID(r)
	if err != nil {
		shared.RenderError(w, r, http.StatusNotFound)
		return
	}
	orderID, err := strconv.ParseInt(r.PostForm.Get("order_id"), 10, 64)
	if err != nil || orderID < 1 {
		shared.RenderError(w, r, http.StatusBadRequest)
		return
	}
	status := r.PostForm.Get("status")
	if status != "active" && status != "inactive" {
		shared.RenderError(w, r, http.StatusBadRequest)
		return
	}
	var quantity *int64
	if r.PostForm.Has("quantity") {
		value := shared.IntForm(r, "quantity")
		quantity = &value
	}
	err = (Service{DB: c.DB}).UpdateOrderProduct(r.Context(), orderID, productID, status, quantity)
	if shared.ScopedFailure(w, r, err) {
		return
	}
	if err != nil {
		r.SetPathValue("id", strconv.FormatInt(orderID, 10))
		r.SetPathValue("action", "product")
		r.PostForm.Set("product_id", strconv.FormatInt(productID, 10))
		c.orderPage(w, r, c.UserError(r, err), 422)
		return
	}
	shared.Redirect(w, r, "/orders/"+strconv.FormatInt(orderID, 10), "product-status-updated")
}
