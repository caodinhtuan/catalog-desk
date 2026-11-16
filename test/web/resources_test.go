package web_test

import (
	"net/url"
	"strings"
	"testing"

	"catalog-desk/test/testutil"
)

// Exercise every shared resource adapter through HTTP to catch mismatched field names/types.
func TestTypedResourcesThroughSharedForms(t *testing.T) {
	db := testutil.Database(t)
	b := authenticatedBrowser(t, db, "manager")
	cases := []struct {
		table  string
		values url.Values
	}{
		{
			"categories",
			url.Values{
				"name": {"Mapping category"},
			},
		},
		{
			"brands",
			url.Values{
				"name": {"Mapping brand"},
			},
		},
		{
			"tags",
			url.Values{
				"name": {"Mapping tag"},
			},
		},
		{
			"customers",
			url.Values{
				"email":     {"mapping@example.test"},
				"full_name": {"Mapping customer"},
				"status":    {"active"},
			},
		},
		{
			"customer_addresses",
			url.Values{
				"customer_id":    {"1"},
				"recipient_name": {"Recipient"},
				"phone":          {"0901234567"},
				"address_line":   {"12 Nguyen Hue"},
				"city":           {"HCM"},
			},
		},
		{"warehouses",
			url.Values{
				"code":   {"map-001"},
				"name":   {"Mapping warehouse"},
				"status": {"active"},
			},
		},
		{
			"products",
			url.Values{
				"category_id": {"1"},
				"brand_id":    {"1"},
				"sku":         {"map-001"},
				"name":        {"Mapping product"},
				"price_vnd":   {"50000"},
				"status":      {"active"},
				"tags":        {"1"},
			},
		},
	}
	for _, tc := range cases {
		t.Run(
			tc.table, func(t *testing.T) {
				b.request("POST", "/"+tc.table, tc.values, 303)
				b.request("GET", "/"+tc.table+"/1", nil, 200)
				w := b.request("GET", "/"+tc.table+"/1/edit", nil, 200)
				if !strings.Contains(
					w.Body.String(),
					`value="`+tc.values.Get("name")+`"`,
				) && tc.values.Get("name") != "" {
					t.Fatal("edit form lost entity name")
				}
				// Resubmit the same record as an update, including optional NULL fields.
				b.request("POST", "/"+tc.table+"/1", tc.values, 303)
				b.request("GET", "/"+tc.table+"?page_size=10", nil, 200)
			},
		)
	}
	// Remove dependants first, respecting foreign keys.
	for _, table := range []string{
		"products",
		"customer_addresses",
		"customers",
		"warehouses",
		"tags",
		"brands",
		"categories",
	} {
		b.request("POST", "/"+table+"/1/delete", nil, 303)
	}
}
