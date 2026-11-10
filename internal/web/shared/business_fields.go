package shared

import (
	"net/http"
	"strings"
)

func prepareBusinessForm(p *Page, r *http.Request) {
	var fields []Field
	switch p.Kind {
	case "inventory":
		fields = []Field{
			RefField("warehouse_id", "Warehouse", "warehouses", true),
			RefField("product_id", "Product", "products", true),
			{
				Name:     "delta",
				Label:    "Quantity change",
				Kind:     "number",
				Required: true,
				Min:      -1000000000,
				Max:      1000000000,
				Help:     "Use a positive number to receive stock, a negative number to remove it.",
			},
		}
	case "order-new":
		fields = []Field{
			RefField("customer_id", "Customer", "customers", true),
			RefField("warehouse_id", "Warehouse", "warehouses", true),
			RefField("address_id", "Delivery address", "customer_addresses", true),
		}
		for _, f := range []Field{TextField("recipient_name", "Recipient", 200, true), TextField("phone", "Phone", 32, true), TextField("address_line", "Address", 500, true), TextField("city", "City", 100, true)} {
			f.Ref = "order-new-address"
			fields = append(fields, f)
		}
	case "order":
		fields = []Field{
			RefField("product_id", "Product", "products", true),
			{
				Name:     "quantity",
				Label:    "Quantity",
				Kind:     "number",
				Required: true,
				Min:      0,
				Max:      10000,
				Help:     "Set to zero to remove an existing item.",
			},
		}
	default:
		return
	}
	if p.Error != "" && len(p.Errors) == 0 && r.Method == "POST" && (p.Kind != "order" || r.PathValue("action") == "items") {
		p.Errors = map[string]string{}
		validateBusinessFields(p, r, fields)
		if len(p.Errors) == 0 {
			p.Errors[businessErrorField(p)] = p.Error
		}
	}
	for _, f := range fields {
		options := p.Options[f.Ref]
		if p.Kind == "inventory" && p.AdjustmentOptions != nil {
			options = p.AdjustmentOptions[f.Ref]
		}
		p.Fields = append(
			p.Fields,
			FormField{
				Field:            f,
				LookupURL:        LookupURL(p.LookupIntent, f.Ref),
				Value:            p.Values[f.Name],
				Error:            p.Errors[f.Name],
				Options:          options,
				HideOptionStatus: (p.Kind == "inventory" || p.Kind == "order") && f.Ref == "products",
			},
		)
	}
}

func validateBusinessFields(p *Page, r *http.Request, fields []Field) {
	for _, f := range fields {
		validateBusinessField(p, r, f)
	}
}

func businessErrorField(p *Page) string {
	key := "delta"
	if p.Kind == "order-new" {
		key = "address_id"
	}
	if p.Kind == "order" {
		key = "quantity"
	}
	if strings.Contains(p.Error, "active customer") {
		key = "customer_id"
	}
	if strings.Contains(p.Error, "active warehouse") {
		key = "warehouse_id"
	}
	if strings.Contains(p.Error, "active product") {
		key = "product_id"
	}
	return key
}

func validateBusinessField(p *Page, r *http.Request, f Field) {
	if f.Ref == "order-new-address" && r.PostForm.Get("address_id") != "new" {
		return
	}
	if f.Name == "address_id" && r.PostForm.Get(f.Name) == "new" {
		return
	}
	n := IntForm(r, f.Name)
	if r.PostForm.Get(f.Name) == "" {
		p.Errors[f.Name] = "This field is required."
		return
	}
	if f.Kind == "select" && n < 1 {
		p.Errors[f.Name] = "Select an option."
	}
	if f.Kind == "number" && (n < f.Min || f.Max > 0 && n > int64(f.Max)) {
		p.Errors[f.Name] = "Enter a valid whole number within the allowed range."
	}
	if f.Name == "delta" && n == 0 {
		p.Errors[f.Name] = "Enter a nonzero quantity."
	}
}
