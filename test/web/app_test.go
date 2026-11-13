package web_test

import (
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"catalog-desk/internal/config"
	"catalog-desk/internal/server"

	"catalog-desk/internal/model"
	"catalog-desk/internal/modules/identity"
	"catalog-desk/internal/modules/orders"
	"catalog-desk/internal/security"
	"catalog-desk/test/testutil"
)

type browser struct {
	t           *testing.T
	h           http.Handler
	cookie      *http.Cookie
	session     *http.Cookie
	preferences map[string]*http.Cookie
}

func (b *browser) request(method, path string, values url.Values, want int) *httptest.ResponseRecorder {
	b.t.Helper()
	if values == nil {
		values = url.Values{}
	}
	if method == http.MethodPost && b.cookie != nil {
		values.Set("csrf", b.cookie.Value)
	}
	r := httptest.NewRequest(method, path, strings.NewReader(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if b.cookie != nil {
		r.AddCookie(b.cookie)
	}
	if b.session != nil {
		r.AddCookie(b.session)
	}
	for _, c := range b.preferences {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	b.h.ServeHTTP(w, r)
	b.captureCookies(w.Result().Cookies())
	if w.Code != want {
		b.t.Fatalf("%s %s: status %d, want %d; body: %s", method, path, w.Code, want, w.Body.String())
	}
	return w
}

func (b *browser) captureCookies(cookies []*http.Cookie) {
	for _, cookie := range cookies {
		b.captureCookie(cookie)
	}
}

func (b *browser) captureCookie(cookie *http.Cookie) {
	switch cookie.Name {
	case "catalog_locale", "catalog_theme":
		if b.preferences == nil {
			b.preferences = map[string]*http.Cookie{}
		}
		b.preferences[cookie.Name] = cookie
	case "catalog_csrf":
		b.cookie = cookie
	case "catalog_session":
		if cookie.MaxAge < 0 {
			b.session = nil
		} else {
			b.session = cookie
		}
	}
}

func TestRoutesAndCSRF(t *testing.T) {
	b := browser{t: t, h: newHandler(&sql.DB{})}
	b.request("GET", "/unknown", nil, 404)
	b.request("GET", "/login", nil, 200)
	if b.cookie == nil || !b.cookie.HttpOnly || b.cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("missing protected CSRF cookie")
	}
	r := httptest.NewRequest("POST", "/categories", strings.NewReader("name=Coffee"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(b.cookie)
	w := httptest.NewRecorder()
	b.h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("missing CSRF: status %d", w.Code)
	}
	w = b.request("POST", "/login", url.Values{"email": {" "}}, 422)
	if !strings.Contains(w.Body.String(), `aria-invalid="true"`) || !strings.Contains(
		w.Body.String(),
		"Enter your email address.",
	) {
		t.Fatal("validation missing inline field error")
	}
}

func TestCategoryCRUD(t *testing.T) {
	db := testutil.Database(t)
	b := authenticatedBrowser(t, db, "admin")
	b.request("GET", "/categories/new", nil, 200)
	w := b.request("POST", "/categories", url.Values{"name": {" Coffee "}, "description": {"Beans"}}, 303)
	if w.Header().Get("Location") != "/categories?notice=saved" {
		t.Fatal("missing redirect after save")
	}
	var id int64
	if err := db.QueryRow("SELECT id FROM categories WHERE name='Coffee'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	path := "/categories/" + strconv.FormatInt(id, 10)
	b.request("GET", path, nil, 200)
	b.request("GET", path+"/edit", nil, 200)
	b.request("POST", path, url.Values{"name": {"Tea"}}, 303)
	w = b.request("GET", "/categories?q=Tea", nil, 200)
	if !strings.Contains(w.Body.String(), "Tea") {
		t.Fatal("saved category missing from search")
	}
	b.request("POST", "/categories", url.Values{"name": {"Tea"}}, 422)
	b.request("POST", path+"/delete", nil, 303)
	b.request("GET", path, nil, 404)
	b.request("POST", path, url.Values{"name": {"Gone"}}, 404)
	b.request("POST", path+"/delete", nil, 404)
}

func TestPagesAndRestrictedDeletion(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	b := authenticatedBrowser(t, db, "admin")
	for _, path := range []string{
		"/",
		"/healthz",
		"/static/app.css",
		"/inventory",
		"/orders",
		"/orders/new",
		"/categories",
		"/brands",
		"/tags",
		"/products",
		"/customers",
		"/customer_addresses",
		"/warehouses",
		"/products/new",
		"/customers/new",
		"/customer_addresses/new",
		"/warehouses/new",
		"/products/" + strconv.FormatInt(f.Product, 10),
	} {
		b.request("GET", path, nil, 200)
	}
	b.request("POST", "/categories/"+strconv.FormatInt(f.Category, 10)+"/delete", nil, 409)
	var count int
	if err := db.QueryRow(
		"SELECT count(*) FROM categories WHERE id=$1",
		f.Category,
	).Scan(&count); err != nil || count != 1 {
		t.Fatalf("restricted category was lost: count=%d err=%v", count, err)
	}
}

func TestOrderItemsShowCurrentProductStatus(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	catalog := orders.Service{DB: db}
	order, err := catalog.CreateDraft(
		testutil.SystemContext(),
		model.Draft{CustomerID: f.Customer, WarehouseID: f.Warehouse, AddressID: f.Address},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.SetItem(testutil.SystemContext(), order, f.Product, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE products SET status='inactive' WHERE id=$1", f.Product); err != nil {
		t.Fatal(err)
	}

	b := authenticatedBrowser(t, db, "manager")
	w := b.request("GET", fmt.Sprintf("/orders/%d", order), nil, 200)
	option := fmt.Sprintf(`<option value="%d"`, f.Product)
	if strings.Contains(orderProductOptions(t, w.Body.String()), option) {
		t.Fatal("inactive product offered for adding to order")
	}
	assertOrderPageShowsProductStatus(t, w.Body.String())
	assertOrderProductCanBeReactivated(t, db, b, order, f.Product, option)
	assertOrderProductRejectsUnknownStatus(t, b, order, f.Product)
}

func orderProductOptions(t *testing.T, body string) string {
	t.Helper()
	_, rest, ok := strings.Cut(body, `<select id="product_id"`)
	if !ok {
		t.Fatal("missing add-product selector")
	}
	return strings.SplitN(rest, "</select>", 2)[0]
}

func assertOrderPageShowsProductStatus(t *testing.T, body string) {
	t.Helper()
	for _, text := range []string{
		">Status</th>", "inactive", `data-product-status="inactive"`, "Edit product",
		"data-product-status-dialog", "Edit order item",
	} {
		if !strings.Contains(body, text) {
			t.Fatalf("order page missing %q", text)
		}
	}
	if !strings.Contains(body, `type="radio" name="status" value="active"`) ||
		!strings.Contains(body, `data-product-edit-quantity`) {
		t.Fatal("product editor status choices or quantity missing")
	}
}

func assertOrderProductCanBeReactivated(t *testing.T, db *sql.DB, b *browser, order, product int64, option string) {
	t.Helper()
	w := b.request(
		"POST", fmt.Sprintf("/products/%d/status", product), url.Values{
			"order_id": {strconv.FormatInt(order, 10)},
			"status":   {"active"},
		}, 303,
	)
	if w.Header().Get("Location") != fmt.Sprintf("/orders/%d?notice=product-status-updated", order) {
		t.Fatalf("status update redirected to %q", w.Header().Get("Location"))
	}
	activePage := b.request("GET", fmt.Sprintf("/orders/%d", order), nil, 200)
	options := orderProductOptions(t, activePage.Body.String())
	if !strings.Contains(options, option) {
		t.Fatal("reactivated product missing from order choices")
	}
	if strings.Contains(options, "· active") {
		t.Fatal("order product options must not append a status label")
	}
	var productStatus string
	if err := db.QueryRow(
		"SELECT status FROM products WHERE id=$1",
		product,
	).Scan(&productStatus); err != nil || productStatus != "active" {
		t.Fatalf("product status = %q, err=%v", productStatus, err)
	}
}

func assertOrderProductRejectsUnknownStatus(t *testing.T, b *browser, order, product int64) {
	t.Helper()
	b.request(
		"POST", fmt.Sprintf("/products/%d/status", product), url.Values{
			"order_id": {strconv.FormatInt(order, 10)},
			"status":   {"unknown"},
		}, 400,
	)
}

func authenticatedBrowser(t *testing.T, db *sql.DB, role string) *browser {
	t.Helper()
	var id int64
	err := db.QueryRow(
		`INSERT INTO users(full_name,email,password_hash,role) 
				VALUES($1,$2,'unused-by-session-tests',$3) 
				RETURNING id`,
		"Test "+role,
		fmt.Sprintf("%s@example.test", role),
		role,
	).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := (identity.Identity{DB: db}).NewSession(testutil.SystemContext(), id)
	if err != nil {
		t.Fatal(err)
	}
	return &browser{
		t:       t,
		h:       newHandler(db),
		session: &http.Cookie{Name: "catalog_session", Value: raw},
		cookie:  &http.Cookie{Name: "catalog_csrf", Value: security.Digest("csrf:" + raw)},
	}
}

// Exercise route registration without a database: every protected endpoint must
// redirect guests after CSRF validation, before any handler accesses storage.
func TestRouterProtectedEndpoints(t *testing.T) {
	b := browser{t: t, h: newHandler(&sql.DB{})}
	b.request("GET", "/login", nil, http.StatusOK)
	routes := []string{
		"GET /",
		"POST /logout",
		"GET /profile",
		"POST /profile",
		"GET /settings",
		"POST /settings",
		"GET /users",
		"GET /users/new",
		"GET /permissions",
		"GET /permissions/new",
		"GET /permissions/read/edit",
		"POST /permissions",
		"POST /permissions/read",
		"POST /permissions/read/delete",
		"GET /roles/new",
		"GET /roles/operator/edit",
		"POST /roles",
		"POST /roles/operator",
		"POST /roles/operator/delete",
		"POST /users",
		"GET /users/1",
		"POST /users/1",
		"GET /inventory",
		"POST /inventory",
		"GET /orders",
		"GET /orders/new",
		"POST /orders",
		"GET /orders/1",
		"GET /orders/1/invoice",
		"POST /orders/1/items",
		"POST /orders/1/confirm",
		"POST /orders/1/cancel",
		"POST /products/1/status",
	}
	for _, resource := range []string{
		"categories",
		"brands",
		"tags",
		"products",
		"customers",
		"customer_addresses",
		"warehouses",
	} {
		for _, route := range []string{
			"GET /%s",
			"GET /%s/new",
			"POST /%s",
			"GET /%s/1",
			"GET /%s/1/edit",
			"POST /%s/1",
			"POST /%s/1/delete",
		} {
			routes = append(routes, fmt.Sprintf(route, resource))
		}
	}
	for _, route := range routes {
		t.Run(
			route, func(t *testing.T) {
				method, path, _ := strings.Cut(route, " ")
				w := b.request(method, path, nil, http.StatusSeeOther)
				if w.Header().Get("Location") != "/login" {
					t.Fatalf("guest redirect: %q", w.Header().Get("Location"))
				}
			},
		)
	}
	for path, contentType := range map[string]string{
		"/static/app.css":     "text/css; charset=utf-8",
		"/static/app.js":      "text/javascript; charset=utf-8",
		"/favicon.ico":        "image/vnd.microsoft.icon",
		"/static/favicon.ico": "image/vnd.microsoft.icon",
		"/static/favicon.svg": "image/svg+xml",
	} {
		w := b.request("GET", path, nil, http.StatusOK)
		if w.Header().Get("Content-Type") != contentType || w.Body.Len() == 0 {
			t.Fatalf("missing asset or incorrect content type: %s", path)
		}
	}
	b.request("GET", "/unknown", nil, http.StatusNotFound)
	b.request("GET", "/static/missing.js", nil, http.StatusNotFound)
	b.request("DELETE", "/products/1", nil, http.StatusMethodNotAllowed)
}

func newHandler(db *sql.DB) http.Handler {
	return server.NewHandler(
		config.DefaultHTTP(),
		server.Dependencies{DB: db, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))},
	)
}
