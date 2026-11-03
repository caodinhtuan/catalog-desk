package shared

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"catalog-desk/internal/model"
)

type Settings = model.WorkspaceSettings
type NavItem struct {
	Label, URL, Icon, Group string
	Active                  bool
}
type Metric struct{ Label, Value, Description, Icon string }

func initials(name string) string {
	parts := strings.Fields(name)
	var out []rune
	for _, p := range parts {
		out = append(out, unicode.ToUpper([]rune(p)[0]))
		if len(out) == 2 {
			break
		}
	}
	return string(out)
}
func Money(value any) string {
	v := fmt.Sprint(value)
	if _, err := strconv.ParseInt(v, 10, 64); err != nil {
		return v
	}
	sign := ""
	if strings.HasPrefix(v, "-") {
		sign = "-"
		v = v[1:]
	}
	for i := len(v) - 3; i > 0; i -= 3 {
		v = v[:i] + "," + v[i:]
	}
	return sign + v
}

func FormatDateTime(value string, locale string) string {
	if value == "" {
		return "-"
	}

	// Parse ISO 8601 / RFC3339.
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return value
	}

	// Convert UTC to application timezone.
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err == nil {
		t = t.In(loc)
	}

	// Format based on locale.
	switch locale {
	case "vi", "vi-VN":
		return t.Format("02/01/2006 15:04")

	case "en-US":
		return t.Format("01/02/2006 03:04 PM")

	case "en-GB":
		return t.Format("02/01/2006 15:04")

	case "ja", "ja-JP":
		return t.Format("2006/01/02 15:04")

	default:
		return t.Format("2006-01-02 15:04")
	}
}

func navigation(p Page) []NavItem {
	items := []NavItem{
		{"Overview", "/", "overview", "Workspace", p.Kind == "dashboard"},
		{"Products", "/products", "products", "Workspace", p.Resource.Name == "products"},
		{"Categories", "/categories", "layers", "Workspace", p.Resource.Name == "categories"},
		{"Brands", "/brands", "briefcase", "Workspace", p.Resource.Name == "brands"},
		{"Tags", "/tags", "tag", "Workspace", p.Resource.Name == "tags"},
		{"Customers", "/customers", "users", "Operations", p.Resource.Name == "customers"},
		{"Addresses", "/customer_addresses", "pin", "Operations", p.Resource.Name == "customer_addresses"},
		{"Warehouses", "/warehouses", "warehouse", "Operations", p.Resource.Name == "warehouses"},
		{"Inventory", "/inventory", "inventory", "Operations", p.Kind == "inventory"},
		{"Orders", "/orders", "orders", "Operations", strings.HasPrefix(p.Kind, "order")},
	}
	items = append(
		items,
		NavItem{"Authorization", "/authorization", "lock", "Administration", p.Kind == "authorization"},
		NavItem{
			"Team & access",
			"/users",
			"users",
			"Administration",
			strings.HasPrefix(p.Kind, "user") || strings.HasPrefix(p.Kind, "role"),
		},
		NavItem{"Permissions", "/permissions", "lock", "Administration", strings.HasPrefix(p.Kind, "permission")},
		NavItem{"Settings", "/settings", "settings", "Administration", p.Kind == "settings"},
	)
	requirements := map[string]string{
		"/":              "workspace.dashboard:read",
		"/inventory":     "inventory.stock:read",
		"/orders":        "sales.orders:read",
		"/authorization": "identity.rbac:manage",
		"/users":         "identity.users:read",
		"/permissions":   "identity.permissions:read",
		"/settings":      "workspace.settings:read",
	}
	visible := items[:0]
	for _, item := range items {
		intent := requirements[item.URL]
		if intent == "" {
			intent = "catalog." + strings.TrimPrefix(item.URL, "/") + ":read"
		}
		if p.Can(intent) {
			visible = append(visible, item)
		}
	}
	items = visible

	return items
}
func pageSubtitle(p Page) string {
	switch p.Kind {
	case "dashboard":
		return "A clear view of your catalog, customers and daily operations."
	case "list":
		return "Keep your " + strings.ToLower(p.Title) + " organized, accurate and up to date."
	case "form":
		return "Manage record details and keep your team working with reliable information."
	case "inventory":
		return "Track availability and keep stock levels under control."
	case "orders":
		return "Follow every order from its first draft to confirmation."
	case "profile":
		return "Manage your personal information and sign-in security."
	case "settings":
		return "Customize the workspace details your team uses every day."
	case "users":
		return "Manage your team and control who can access your workspace."
	default:
		return "Everything your team needs, in one organized workspace."
	}
}
