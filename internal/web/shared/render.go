package shared

import (
	"bytes"
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"

	"catalog-desk/internal/i18n"
	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/web/view"
)

var templates = template.Must(
	template.New("pages").
		Funcs(
			template.FuncMap{
				"money":    Money,
				"initials": initials,
				"datetime": FormatDateTime,
			},
		).
		ParseFS(
			view.Files,
			"templates/layouts/*.gohtml",
			"templates/partials/*.gohtml",
			"templates/components/*.gohtml",
			"templates/auth/*.gohtml",
			"templates/errors/*.gohtml",
			"templates/resources/*.gohtml",
			"templates/pages/*.gohtml",
		),
)

type Option = repository.Option
type Row = repository.Row
type FormField struct {
	Field
	LookupURL        string
	Value, Error     string
	Options          []Option
	Locale           string
	HideOptionStatus bool
}
type QuantityEdit struct {
	ProductID    int64
	Value, Error string
}

type Page struct {
	Invoice                                   *model.OrderInvoice
	Sorting, RoleSorting                      repository.Sort
	SortQuery                                 url.Values
	LookupIntent                              string
	PaginationFilters                         map[string]string
	EffectiveActions                          []EffectiveAction
	AdjustmentOptions                         map[string][]Option
	PolicyMode                                string
	SelectedBinding                           *model.ResourcePermission
	PolicyBindings                            []model.ResourcePermission
	PolicyMissingBindings                     []string
	PolicyMissingGrants                       int
	QuantityEdit                              QuantityEdit
	PermissionNames                           map[string]string
	Permissions                               []model.Permission
	Permission                                model.Permission
	Roles                                     []model.Role
	Role                                      model.Role
	PermissionGroups                          []PermissionGroup
	SelectedRoles                             map[string]bool
	Locales                                   []i18n.Locale
	Language                                  i18n.Locale
	Locale, Theme, ReturnTo                   string
	User                                      *model.User
	Nav                                       []NavItem
	Settings                                  Settings
	Subtitle                                  string
	Users                                     []model.User
	Recent                                    []Row
	Metrics                                   []Metric
	Total, PageNumber, PageSize, Start, End   int
	StatusFilter                              string
	Title, Kind, CSRF, Message, Error, Action string
	Resource                                  Resource
	Fields                                    []FormField
	Rows                                      []Row
	Headers                                   []string
	ID, Query                                 string
	Previous, Next                            int
	Options                                   map[string][]Option
	Values                                    map[string]string
	Errors                                    map[string]string
	Tags                                      []Option
	SelectedTags                              map[string]bool
	Stats                                     []Option
	Order                                     *model.OrderDetail
	Lines                                     []model.OrderLine
}

func (a *Base) renderPage(w http.ResponseWriter, r *http.Request, p Page, status int) {
	p.CSRF, _ = r.Context().Value(CSRFKey{}).(string)
	p.User = CurrentUser(r)
	p.Locale, p.Theme = Preferences(r)
	p.Locales = i18n.Locales()
	p.Language = i18n.Language(p.Locale)
	p.ReturnTo = r.URL.RequestURI()
	p.Settings = Settings{Name: "Catalog Desk", ContactEmail: "hello@catalogdesk.demo", LowStock: 20}
	if p.User != nil {
		if settings, ok := r.Context().Value(WorkspaceKey{}).(Settings); ok {
			p.Settings = settings
		}

		p.Nav = navigation(p)
	}
	if p.Subtitle == "" {
		p.Subtitle = pageSubtitle(p)
	}
	prepareBusinessForm(&p, r)
	p.Fields = identityFields(p)
	translateFields(&p)
	p.Error = p.T(p.Error)
	for key, value := range p.Errors {
		p.Errors[key] = p.T(value)
	}
	if p.Message == "" && r.Method == http.MethodGet && p.Error == "" && len(p.Errors) == 0 {
		switch r.URL.Query().Get("notice") {
		case "saved":
			p.Message = "Changes saved."
		case "registered":
			p.Message = "Your account is ready. Sign in to continue."
		case "signed-out":
			p.Message = "You have been signed out."
		case "credentials-updated":
			p.Message = "Your sign-in details were updated. Please sign in again."
		case "deleted":
			p.Message = "Record deleted."
		case "adjusted":
			p.Message = "Stock adjustment recorded."
		case "confirmed":
			p.Message = "Order confirmed and stock deducted."
		case "cancelled":
			p.Message = "Order cancelled."
		case "product-status-updated":
			p.Message = "Product status updated."
		}
	}
	var b bytes.Buffer
	p.Message = p.T(p.Message)
	if err := templates.ExecuteTemplate(&b, "layout", p); err != nil {
		a.Fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err := w.Write(b.Bytes())
	if err != nil {
		return
	}
}

func (p Page) T(key string) string      { return i18n.Translate(p.Locale, key) }
func (f FormField) T(key string) string { return i18n.Translate(f.Locale, key) }

type StatusView struct{ Value, Locale string }

func (s StatusView) T(key string) string      { return i18n.Translate(s.Locale, key) }
func (p Page) Status(value string) StatusView { return StatusView{value, p.Locale} }
func (p Page) FieldLabel(key string) string {
	for _, field := range p.Fields {
		if field.Name == key {
			return field.Label
		}
	}
	labels := map[string]string{
		"email":        emailAddressLabel,
		"password":     "Password",
		"warehouse_id": "Warehouse",
		"product_id":   "Product",
		"delta":        "Quantity change",
		"quantity":     "Quantity",
		"customer_id":  "Customer",
		"address_id":   "Delivery address",
	}
	if label, ok := labels[key]; ok {
		return p.T(label)
	}
	return key
}
func (p Page) ValidationMessages() string {
	keys := []string{
		"Use at least 12 characters and at most 1,024 bytes.",
		"Show password",
		"Hide password",
		"Enter a positive whole number.",
		"Quantity must be greater than zero.",
		"Quantity cannot exceed 10,000.",
		"Unable to connect. Please try again.",
		"Only active products can be added to orders.",
		"No results found.",
		"Page Down loads more choices. Enter retries after an error.",
		"Load more",
		"Loading…",
		"Could not load choices.",
		"Retry",
		"Choose at most 50 tags.",
		"Please review your information",
		"Fix {count} fields before continuing.",
		"This field is required.",
		"Enter a valid email address.",
		"Select an option.",
		"Use at least {min} characters.",
		"Use at most {max} characters.",
		"Enter a whole number.",
		"Enter a number of at least {min}.",
		"Enter a number no greater than {max}.",
		"Use 3–32 uppercase letters, digits, or hyphens.",
		"Passwords do not match.",
		"Enter your current password to change your email or password.",
		"Saving…",
		"Signing in…",
		"Please confirm before continuing.",
	}
	values := map[string]string{}
	for _, key := range keys {
		values[key] = p.T(key)
	}
	data, _ := json.Marshal(values)
	return string(data)
}

// Can is the template equivalent of the backend's exact permission check.
func (p Page) Can(code string) bool { return p.User != nil && p.User.HasPermission(code) }

// PolicyName resolves display text from catalog metadata without changing its grant code.
func (p Page) PolicyName(code string) string {
	if name, ok := p.PermissionNames[code]; ok {
		return p.T(name)
	}
	return code
}

func translateFields(p *Page) {
	for i := range p.Fields {
		p.Fields[i].Locale = p.Locale
		p.Fields[i].Label = p.T(p.Fields[i].Label)
		p.Fields[i].Error = p.T(p.Fields[i].Error)
		p.Fields[i].Help = p.T(p.Fields[i].Help)
		if p.Fields[i].Ref == "status" || p.Fields[i].Ref == "roles" {
			for j := range p.Fields[i].Options {
				p.Fields[i].Options[j].Label = p.T(p.Fields[i].Options[j].Label)
			}
		}
	}

}
