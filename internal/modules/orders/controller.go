package orders

import (
	"net/http"
	"strconv"
	"strings"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/web/shared"
)

func (c *Controller) List(w http.ResponseWriter, r *http.Request) {
	page, pageSize := shared.Pagination(r)
	filters, errs := ParseFilters(r.URL.Query())
	p := shared.Page{
		LookupIntent:      "sales.orders:read",
		Title:             "Orders",
		Kind:              "orders",
		PageNumber:        page,
		PageSize:          pageSize,
		Errors:            errs,
		Values:            map[string]string{},
		Options:           map[string][]shared.Option{},
		PaginationFilters: map[string]string{},
	}
	shared.InitSort(&p, r, SortColumns())
	filters.Sort = p.Sorting
	for _, key := range []string{"status", "customer_id", "created_from", "created_to"} {
		v := r.URL.Query().Get(key)
		p.Values[key] = v
		if v != "" {
			p.PaginationFilters[key] = v
		}
	}
	// Listing orders permits customer lookup for its filter, matching create-order dependencies.
	options, err := c.BoundedOptions(
		r.Context(),
		"customers",
		[]string{r.URL.Query().Get("customer_id")},
		0,
		false,
	)
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	p.Options["customers"] = options
	if len(errs) > 0 {
		c.Render(w, r, p, http.StatusUnprocessableEntity)
		return
	}
	records, err := (Repository{DB: c.DB}).List(r.Context(), page, pageSize, filters)
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	p.Total, err = (Repository{DB: c.DB}).Count(r.Context(), filters)
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	p.Start = (page-1)*pageSize + 1
	p.End = (page-1)*pageSize + min(len(records), pageSize)
	if len(records) == 0 {
		p.Start = 0
		p.End = 0
	}
	p.Rows = records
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
func (c *Controller) orderForm(
	w http.ResponseWriter,
	r *http.Request,
	message string,
	status int,
	errors ...map[string]string,
) {
	p := shared.Page{
		LookupIntent: "sales.orders:create",
		Title:        "New order",
		Kind:         "order-new",
		Error:        message,
		Options:      map[string][]shared.Option{},
		Values:       map[string]string{},
	}
	if len(errors) > 0 {
		p.Errors = errors[0]
	}
	for _, name := range []string{"customers", "warehouses", "customer_addresses"} {
		parent := int64(0)
		if name == "customer_addresses" {
			parent = shared.IntForm(r, "customer_id")
		}
		field := map[string]string{
			"customers":          "customer_id",
			"warehouses":         "warehouse_id",
			"customer_addresses": "address_id",
		}[name]
		opts, err := c.BoundedOptions(r.Context(), name, []string{r.PostForm.Get(field)}, parent, false)
		if err != nil {
			c.Fail(w, r, err)
			return
		}
		p.Options[name] = opts
	}
	if u := shared.CurrentUser(r); u != nil && u.HasPermission("catalog.customer_addresses:create") {
		p.Options["customer_addresses"] = append(
			p.Options["customer_addresses"],
			shared.Option{Value: "new", Label: "+ Add a new address"},
		)
	}
	for _, key := range []string{
		"customer_id",
		"warehouse_id",
		"address_id",
		"recipient_name",
		"phone",
		"address_line",
		"city",
	} {
		p.Values[key] = r.PostForm.Get(key)
	}
	c.Render(w, r, p, status)
}
func (c *Controller) Create(w http.ResponseWriter, r *http.Request) {
	d := model.Draft{
		CustomerID:  shared.IntForm(r, "customer_id"),
		WarehouseID: shared.IntForm(r, "warehouse_id"),
		AddressID:   shared.IntForm(r, "address_id"),
	}
	if r.PostForm.Get("address_id") == "new" {
		resource, _ := shared.ResourceByName("customer_addresses")
		values := map[string]string{}
		for _, key := range []string{"customer_id", "recipient_name", "phone", "address_line", "city"} {
			values[key] = strings.TrimSpace(r.PostForm.Get(key))
		}
		errs := shared.ValidateFields(resource, values)
		if len(errs) > 0 {
			c.orderForm(w, r, "Check the fields below before continuing.", 422, errs)
			return
		}
		d.NewAddress = &model.CustomerAddress{
			RecipientName: values["recipient_name"],
			Phone:         values["phone"],
			AddressLine:   values["address_line"],
			City:          values["city"],
		}
	}
	id, err := (Service{DB: c.DB, Cache: c.Cache}).CreateDraft(r.Context(), d)
	if shared.ScopedFailure(w, r, err) {
		return
	}
	if err != nil {
		c.orderForm(w, r, c.UserError(r, err), 422)
		return
	}
	shared.Redirect(w, r, orderPathPrefix+strconv.FormatInt(id, 10), "saved")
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
		LookupIntent: "sales.orders:update",
		Title:        "Order #" + strconv.FormatInt(id, 10),
		Kind:         "order",
		Order:        &o,
		Error:        message,
		Options:      map[string][]shared.Option{},
		Values:       map[string]string{},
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
	opts, err := c.BoundedOptions(
		repository.WithRecordPermission(r.Context(), "sales.orders:update"),
		"products",
		[]string{p.Values["product_id"]},
		0,
		true,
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
	shared.Redirect(w, r, orderPathPrefix+strconv.FormatInt(id, 10), notice)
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
	shared.Redirect(w, r, orderPathPrefix+strconv.FormatInt(orderID, 10), "product-status-updated")
}

const orderPathPrefix = "/orders/"
