package shared

import (
	"fmt"
	"net/mail"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Field struct {
	Name, Label, Kind, Ref string
	Help                   string
	Required               bool
	Max                    int
	Min                    int64
}
type Resource struct {
	Name, Title, Singular string
	Fields                []Field
}

func TextField(name, label string, maxLength int, required bool) Field {
	return Field{Name: name, Label: label, Kind: "text", Max: maxLength, Required: required}
}
func RefField(name, label, resourceName string, required bool) Field {
	return Field{Name: name, Label: label, Kind: "select", Ref: resourceName, Required: required}
}
func StatusField() Field {
	return Field{Name: "status", Label: "Status", Kind: "select", Ref: "status", Required: true}
}

var Resources = []Resource{
	{
		"categories",
		"Categories",
		"category",
		[]Field{
			TextField("name", "Name", 100, true),
			TextField("description", "Description", 1000, false),
		},
	},
	{
		"brands", "Brands", "brand", []Field{
			TextField("name", "Name", 100, true),
		},
	},
	{
		"tags", "Tags", "tag", []Field{
			TextField("name", "Name", 50, true),
		},
	},
	{
		"products",
		"Products",
		"product",
		[]Field{
			RefField("category_id", "Category", "categories", true),
			RefField("brand_id", "Brand", "brands", false),
			TextField("sku", "SKU", 32, true),
			TextField("name", "Name", 200, true),
			{Name: "price_vnd", Label: "Price (VND)", Kind: "number", Required: true},
			StatusField(),
		},
	},
	{
		"customers",
		"Customers",
		"customer",
		[]Field{
			TextField("email", "Email", 254, true),
			TextField("full_name", fullNameLabel, 200, true),
			StatusField(),
		},
	},
	{
		"customer_addresses",
		"Customer addresses",
		"address",
		[]Field{
			RefField("customer_id", "Customer", "customers", true),
			TextField("recipient_name", "Recipient", 200, true),
			TextField("phone", "Phone", 32, true),
			TextField("address_line", "Address", 500, true),
			TextField("city", "City", 100, true),
		},
	},
	{
		"warehouses",
		"Warehouses",
		"warehouse",
		[]Field{
			TextField("code", "Code", 32, true),
			TextField("name", "Name", 100, true),
			StatusField(),
		},
	},
}

func ResourceByName(name string) (Resource, bool) {
	for _, r := range Resources {
		if r.Name == name {
			return r, true
		}
	}
	return Resource{}, false
}
func ValidateFields(r Resource, values map[string]string) map[string]string {
	errors := map[string]string{}
	for _, f := range r.Fields {
		v := strings.TrimSpace(values[f.Name])
		values[f.Name] = v
		if v == "" {
			if f.Required {
				errors[f.Name] = "This field is required."
			}
			continue
		}
		if message := validateField(f, v, values); message != "" {
			errors[f.Name] = message
		}
	}
	return errors
}

func validateField(f Field, v string, values map[string]string) string {
	message := ""
	switch {
	case f.Kind == "number" || (f.Kind == "select" && f.Ref != "status"):
		n, err := strconv.ParseInt(v, 10, 64)
		minimum := f.Min
		if f.Kind == "select" {
			minimum = 1
		}
		if err != nil || n < minimum {
			message = fmt.Sprintf("Enter a whole number of at least %d.", minimum)
		}
	case f.Ref == "status":
		if v != "active" && v != "inactive" {
			message = "Choose active or inactive."
		}
	default:
		return validateTextField(f, v, values)
	}

	return message
}

func validateTextField(f Field, v string, values map[string]string) string {
	message := ""
	if f.Max > 0 && utf8.RuneCountInString(v) > f.Max {
		message = fmt.Sprintf("Use at most %d characters.", f.Max)
	}
	if result := validateCodeField(f, v, values); result != "" {
		message = result
	}
	if f.Name == "email" {
		a, err := mail.ParseAddress(v)
		if err != nil || a.Address != v || strings.ContainsAny(v, " \t\r\n") || strings.IndexFunc(
			v,
			func(c rune) bool { return c < 32 || c > 126 },
		) >= 0 {
			message = "Enter a valid email address."
		}
	}
	if f.Name == "phone" && utf8.RuneCountInString(v) < 3 {
		message = "Use at least 3 characters."
	}
	return message
}

func validateCodeField(f Field, v string, values map[string]string) string {
	message := ""
	if f.Name == "sku" || f.Name == "code" {
		v = strings.ToUpper(v)
		values[f.Name] = v
		if len(v) < 3 || strings.IndexFunc(
			v,
			func(c rune) bool { return !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') },
		) >= 0 {
			message = "Use 3–32 uppercase letters, digits, or hyphens."
		}
	}
	return message
}
