package bdd_test

import (
	"database/sql"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cucumber/godog"

	"catalog-desk/internal/config"
	"catalog-desk/internal/modules/identity"
	"catalog-desk/internal/security"
	"catalog-desk/internal/server"
	"catalog-desk/test/testutil"
)

var pageScenarioCounter atomic.Uint64

type loginScenario struct {
	handler  http.Handler
	response *httptest.ResponseRecorder
	csrf     string
}

func (s *loginScenario) openLoginPage() error {
	s.response = httptest.NewRecorder()
	s.handler.ServeHTTP(s.response, httptest.NewRequest(http.MethodGet, "/login", nil))
	if s.response.Code != http.StatusOK {
		return fmt.Errorf("GET /login returned %d, want %d", s.response.Code, http.StatusOK)
	}
	for _, cookie := range s.response.Result().Cookies() {
		if cookie.Name == "catalog_csrf" {
			s.csrf = cookie.Value
		}
	}
	if s.csrf == "" {
		return fmt.Errorf("GET /login did not set the CSRF cookie")
	}
	return nil
}

func (s *loginScenario) submitWithoutEmail() error {
	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("password=secret&csrf="+s.csrf))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(&http.Cookie{Name: "catalog_csrf", Value: s.csrf})
	s.response = httptest.NewRecorder()
	s.handler.ServeHTTP(s.response, request)
	return nil
}

func (s *loginScenario) responseShowsEmailValidation() error {
	if s.response.Code != http.StatusUnprocessableEntity || !strings.Contains(
		s.response.Body.String(),
		"Enter your email address.",
	) {
		return fmt.Errorf(
			"missing email response was status %d with body %q",
			s.response.Code,
			s.response.Body.String(),
		)
	}
	return nil
}

func TestFeatures(t *testing.T) {
	suite := godog.TestSuite{
		ScenarioInitializer: func(ctx *godog.ScenarioContext) {
			s := &loginScenario{handler: newBDDHandler()}
			ctx.Step(`^I open the login page$`, s.openLoginPage)
			ctx.Step(`^I submit the login form without an email address$`, s.submitWithoutEmail)
			ctx.Step(`^the response should ask me to enter my email address$`, s.responseShowsEmailValidation)
		},
		Options: &godog.Options{Format: "pretty", Paths: []string{"features/login.feature"}, TestingT: t},
	}
	if suite.Run() != 0 {
		t.Fatal("Godog scenarios failed")
	}
}

func TestAccountFeatures(t *testing.T) {
	db := testutil.Database(t)
	suite := godog.TestSuite{
		ScenarioInitializer: func(ctx *godog.ScenarioContext) {
			s := &accountScenario{db: db, handler: newBusinessBDDHandler(db)}
			ctx.Step(`^I open the registration page$`, s.openRegistrationPage)
			ctx.Step(`^I register a new viewer account$`, s.registerViewer)
			ctx.Step(`^the account should be ready for sign in$`, s.registrationReady)
			ctx.Step(`^I sign in with the new account$`, s.signIn)
			ctx.Step(`^I should reach an account landing page$`, s.accountLandingReady)
		},
		Options: &godog.Options{Format: "pretty", Paths: []string{"features/accounts.feature"}, TestingT: t},
	}
	if suite.Run() != 0 {
		t.Fatal("account feature scenarios failed")
	}
}

type accountScenario struct {
	db       *sql.DB
	handler  http.Handler
	csrf     string
	response *httptest.ResponseRecorder
}

func (s *accountScenario) openRegistrationPage() error {
	s.response = httptest.NewRecorder()
	s.handler.ServeHTTP(s.response, httptest.NewRequest(http.MethodGet, "/register", nil))
	if s.response.Code != http.StatusOK {
		return fmt.Errorf("GET /register returned %d", s.response.Code)
	}
	for _, cookie := range s.response.Result().Cookies() {
		if cookie.Name == "catalog_csrf" {
			s.csrf = cookie.Value
		}
	}
	if s.csrf == "" || !strings.Contains(s.response.Body.String(), `name="new_password"`) {
		return fmt.Errorf("registration form or CSRF cookie missing")
	}
	return nil
}

func (s *accountScenario) registerViewer() error {
	values := url.Values{
		"full_name": {"BDD New Viewer"}, "email": {"bdd-new-viewer@example.test"},
		"new_password": {"bdd-safe-password-123"}, "confirm_password": {"bdd-safe-password-123"},
	}
	s.response = s.post("/register", values)
	if s.response.Code != http.StatusSeeOther || s.response.Header().Get("Location") != "/login?notice=registered" {
		return fmt.Errorf("registration returned status %d, location %q", s.response.Code, s.response.Header().Get("Location"))
	}
	return nil
}

func (s *accountScenario) registrationReady() error {
	var role string
	if err := s.db.QueryRow("SELECT role FROM users WHERE email=$1", "bdd-new-viewer@example.test").Scan(&role); err != nil {
		return fmt.Errorf("registered account missing: %w", err)
	}
	if role != "viewer" {
		return fmt.Errorf("registered role is %q, want viewer", role)
	}
	s.response = httptest.NewRecorder()
	s.handler.ServeHTTP(s.response, httptest.NewRequest(http.MethodGet, "/login?notice=registered", nil))
	if s.response.Code != http.StatusOK || !strings.Contains(s.response.Body.String(), "Your account is ready. Sign in to continue.") {
		return fmt.Errorf("registration notice missing from login page")
	}
	return nil
}

func (s *accountScenario) signIn() error {
	s.response = s.post("/login", url.Values{"email": {"bdd-new-viewer@example.test"}, "password": {"bdd-safe-password-123"}})
	if s.response.Code != http.StatusSeeOther || s.response.Header().Get("Location") != "/access" {
		return fmt.Errorf("sign in returned status %d, location %q", s.response.Code, s.response.Header().Get("Location"))
	}
	return nil
}

func (s *accountScenario) accountLandingReady() error {
	var session string
	for _, cookie := range s.response.Result().Cookies() {
		if cookie.Name == "catalog_session" {
			session = cookie.Value
		}
	}
	if session == "" {
		return fmt.Errorf("sign in did not issue a session cookie")
	}
	request := httptest.NewRequest(http.MethodGet, "/access", nil)
	request.AddCookie(&http.Cookie{Name: "catalog_session", Value: session})
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, request)
	if rec.Code == http.StatusSeeOther {
		location, err := url.Parse(rec.Header().Get("Location"))
		if err != nil || location.Path == "" || location.Path == "/access" {
			return fmt.Errorf("invalid account landing redirect %q", rec.Header().Get("Location"))
		}
		request = httptest.NewRequest(http.MethodGet, location.Path, nil)
		request.AddCookie(&http.Cookie{Name: "catalog_session", Value: session})
		rec = httptest.NewRecorder()
		s.handler.ServeHTTP(rec, request)
	}
	if rec.Code != http.StatusOK {
		return fmt.Errorf("account landing page returned status %d", rec.Code)
	}
	return nil
}

func (s *accountScenario) post(path string, values url.Values) *httptest.ResponseRecorder {
	values.Set("csrf", s.csrf)
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(&http.Cookie{Name: "catalog_csrf", Value: s.csrf})
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, request)
	return rec
}

func TestFeaturesInBrowser(t *testing.T) {
	if os.Getenv("BDD_BROWSER") != "1" {
		t.Skip("set BDD_BROWSER=1 to run the visible business-page BDD walkthrough")
	}
	db := testutil.Database(t)
	fixture := testutil.Seed(t, db)
	var userID int64
	if err := db.QueryRow(
		`INSERT INTO users(full_name,email,password_hash,role) VALUES($1,$2,'unused-by-bdd','manager') RETURNING id`,
		"BDD Browser Manager",
		fmt.Sprintf("bdd-browser-%d@example.test", pageScenarioCounter.Add(1)),
	).Scan(&userID); err != nil {
		t.Fatalf("create browser BDD user: %v", err)
	}
	session, err := (identity.Identity{DB: db}).NewSession(testutil.SystemContext(), userID)
	if err != nil {
		t.Fatalf("create browser BDD session: %v", err)
	}
	httpServer := httptest.NewServer(newBusinessBDDHandler(db))
	defer httpServer.Close()
	command := exec.Command("node", "browser/login.mjs")
	command.Env = append(os.Environ(),
		"BDD_BASE="+httpServer.URL,
		"BDD_SESSION="+session,
		"BDD_PRODUCT_ID="+strconv.FormatInt(fixture.Product, 10),
	)
	output, err := command.CombinedOutput()
	t.Log(string(output))
	if err != nil {
		t.Fatal(err)
	}
}

func newBDDHandler() http.Handler {
	return server.NewHandler(
		config.DefaultHTTP(), server.Dependencies{
			DB:     &sql.DB{},
			Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		},
	)
}

func newBusinessBDDHandler(db *sql.DB) http.Handler {
	return server.NewHandler(
		config.DefaultHTTP(), server.Dependencies{
			DB:     db,
			Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		},
	)
}

type pageScenario struct {
	db          *sql.DB
	fixture     testutil.Fixture
	handler     http.Handler
	csrf        string
	session     string
	response    *httptest.ResponseRecorder
	orderURL    string
	resource    string
	recordID    int64
	fields      url.Values
	display     string
	updated     string
	labelKey    string
	brandID     int64
	tagID       int64
	stockBefore int64
	stockAfter  int64
}

func (s *pageScenario) signInAs(role string) error {
	var userID int64
	email := fmt.Sprintf("bdd-%d@example.test", pageScenarioCounter.Add(1))
	if err := s.db.QueryRow(
		`INSERT INTO users(full_name,email,password_hash,role)
		 VALUES($1,$2,'unused-by-bdd',$3) RETURNING id`,
		"BDD "+role,
		email,
		role,
	).Scan(&userID); err != nil {
		return fmt.Errorf("create %s scenario user: %w", role, err)
	}
	session, err := (identity.Identity{DB: s.db}).NewSession(testutil.SystemContext(), userID)
	if err != nil {
		return fmt.Errorf("create scenario session: %w", err)
	}
	s.session = session
	s.csrf = security.Digest("csrf:" + session)
	return nil
}

func (s *pageScenario) openPage(path string) error {
	s.response = s.request(http.MethodGet, path, nil)
	return nil
}

func (s *pageScenario) pageContains(expected string) error {
	if s.response == nil {
		return fmt.Errorf("no page response is available")
	}
	body := html.UnescapeString(s.response.Body.String())
	if s.response.Code != http.StatusOK || !strings.Contains(body, expected) {
		return fmt.Errorf("GET page returned status %d; expected content %q", s.response.Code, expected)
	}
	return nil
}

func (s *pageScenario) adjustSeededStock() error {
	err := s.db.QueryRow(
		"SELECT quantity FROM inventory_balances WHERE warehouse_id=$1 AND product_id=$2",
		s.fixture.Warehouse,
		s.fixture.Product,
	).Scan(&s.stockBefore)
	if err != nil && err != sql.ErrNoRows {
		return fmt.Errorf("read opening stock: %w", err)
	}
	s.stockAfter = s.stockBefore + 5
	values := url.Values{
		"warehouse_id": {strconv.FormatInt(s.fixture.Warehouse, 10)},
		"product_id":   {strconv.FormatInt(s.fixture.Product, 10)},
		"delta":        {"5"},
		"key":          {fmt.Sprintf("bdd-inventory-%d", pageScenarioCounter.Add(1))},
	}
	s.response = s.request(http.MethodPost, "/inventory", values)
	if s.response.Code != http.StatusSeeOther {
		return fmt.Errorf("inventory adjustment returned status %d", s.response.Code)
	}
	s.response = s.request(http.MethodGet, "/inventory", nil)
	return nil
}

func (s *pageScenario) filterInventoryForSeededRecords() error {
	query := url.Values{
		"warehouse_id": {strconv.FormatInt(s.fixture.Warehouse, 10)},
		"product_id":   {strconv.FormatInt(s.fixture.Product, 10)},
	}
	s.response = s.request(http.MethodGet, "/inventory?"+query.Encode(), nil)
	return nil
}

func (s *pageScenario) inventoryFiltersAreRetained() error {
	body := s.response.Body.String()
	warehouse := optionSelected(body, "inventory-filter-warehouse", s.fixture.Warehouse)
	product := optionSelected(body, "inventory-filter-product", s.fixture.Product)
	if s.response.Code != http.StatusOK || !warehouse || !product ||
		!strings.Contains(body, "Stock for the selected warehouse and product filters.") {
		return fmt.Errorf(
			"inventory filters not retained: status=%d warehouse=%t product=%t summary=%t",
			s.response.Code,
			warehouse,
			product,
			strings.Contains(body, "Stock for the selected warehouse and product filters."),
		)
	}
	return nil
}

func optionSelected(body, selectID string, value int64) bool {
	_, options, ok := strings.Cut(body, `id="`+selectID+`"`)
	if !ok {
		return false
	}
	options, _, ok = strings.Cut(options, "</select>")
	if !ok {
		return false
	}
	_, option, ok := strings.Cut(options, fmt.Sprintf(`value="%d"`, value))
	if !ok {
		return false
	}
	option, _, _ = strings.Cut(option, ">")
	return strings.Contains(option, "selected")
}

func (s *pageScenario) filterOrdersForSeededCustomer() error {
	query := url.Values{
		"status":      {"draft"},
		"customer_id": {strconv.FormatInt(s.fixture.Customer, 10)},
	}
	s.response = s.request(http.MethodGet, "/orders?"+query.Encode(), nil)
	return nil
}

func (s *pageScenario) openOverview() error {
	s.response = s.request(http.MethodGet, "/", nil)
	return nil
}

func (s *pageScenario) overviewLinksToNewOrder() error {
	body := s.response.Body.String()
	if s.orderURL == "" || s.response.Code != http.StatusOK || !strings.Contains(body, "Recent orders") ||
		!strings.Contains(body, `href="`+s.orderURL+`"`) || !strings.Contains(html.UnescapeString(body), "Tuan") {
		return fmt.Errorf("overview did not show the recent order link and customer (status %d)", s.response.Code)
	}
	return nil
}

func (s *pageScenario) createDraftOrderWithNewAddress() error {
	values := url.Values{
		"customer_id":    {strconv.FormatInt(s.fixture.Customer, 10)},
		"warehouse_id":   {strconv.FormatInt(s.fixture.Warehouse, 10)},
		"address_id":     {"new"},
		"recipient_name": {"BDD Recipient"},
		"phone":          {"0907654321"},
		"address_line":   {"99 BDD Street"},
		"city":           {"Da Nang"},
	}
	s.response = s.request(http.MethodPost, "/orders", values)
	if s.response.Code != http.StatusSeeOther {
		return fmt.Errorf("creating order with a new address returned %d: %s", s.response.Code, s.response.Body.String())
	}
	location, err := url.Parse(s.response.Header().Get("Location"))
	if err != nil {
		return fmt.Errorf("parse order redirect: %w", err)
	}
	s.orderURL = location.Path
	s.response = s.request(http.MethodGet, s.orderURL, nil)
	var recipient, address, city string
	if err := s.db.QueryRow("SELECT recipient_name,address_line,city FROM orders WHERE id=$1", orderIDFromPath(s.orderURL)).Scan(&recipient, &address, &city); err != nil {
		return fmt.Errorf("read order delivery snapshot: %w", err)
	}
	if recipient != "BDD Recipient" || address != "99 BDD Street" || city != "Da Nang" {
		return fmt.Errorf("unexpected delivery snapshot: %q, %q, %q", recipient, address, city)
	}
	return nil
}

func orderIDFromPath(path string) string { return path[strings.LastIndex(path, "/")+1:] }

func (s *pageScenario) changeSeededProductQuantity(quantity string) error {
	values := url.Values{"product_id": {strconv.FormatInt(s.fixture.Product, 10)}, "quantity": {quantity}}
	s.response = s.request(http.MethodPost, s.orderURL+"/quantity", values)
	if s.response.Code != http.StatusSeeOther {
		return fmt.Errorf("changing item quantity returned %d: %s", s.response.Code, s.response.Body.String())
	}
	s.response = s.request(http.MethodGet, s.orderURL, nil)
	return nil
}

func (s *pageScenario) orderShowsQuantity(expected string) error {
	var quantity string
	if err := s.db.QueryRow("SELECT quantity::text FROM order_items WHERE order_id=$1 AND product_id=$2", orderIDFromPath(s.orderURL), s.fixture.Product).Scan(&quantity); err != nil {
		return fmt.Errorf("read order item quantity: %w", err)
	}
	if quantity != expected {
		return fmt.Errorf("order item quantity is %s, want %s", quantity, expected)
	}
	return nil
}

func (s *pageScenario) createDraftOrder() error {
	values := url.Values{
		"customer_id":  {strconv.FormatInt(s.fixture.Customer, 10)},
		"warehouse_id": {strconv.FormatInt(s.fixture.Warehouse, 10)},
		"address_id":   {strconv.FormatInt(s.fixture.Address, 10)},
	}
	s.response = s.request(http.MethodPost, "/orders", values)
	if s.response.Code != http.StatusSeeOther {
		return fmt.Errorf("creating draft order returned status %d: %s", s.response.Code, s.response.Body.String())
	}
	location, err := url.Parse(s.response.Header().Get("Location"))
	if err != nil {
		return fmt.Errorf("parse order redirect: %w", err)
	}
	s.orderURL = location.Path
	s.response = s.request(http.MethodGet, s.orderURL, nil)
	return nil
}

func (s *pageScenario) addSeededProductToOrder() error {
	if s.orderURL == "" {
		return fmt.Errorf("create a draft order before adding a product")
	}
	values := url.Values{
		"product_id": {strconv.FormatInt(s.fixture.Product, 10)},
		"quantity":   {"2"},
	}
	s.response = s.request(http.MethodPost, s.orderURL+"/items", values)
	if s.response.Code != http.StatusSeeOther {
		return fmt.Errorf("adding the seeded product returned status %d", s.response.Code)
	}
	s.response = s.request(http.MethodGet, s.orderURL, nil)
	return nil
}

func (s *pageScenario) previewOrderInvoice() error {
	if s.orderURL == "" {
		return fmt.Errorf("create a draft order before opening its invoice")
	}
	s.response = s.request(http.MethodGet, s.orderURL+"/invoice", nil)
	return nil
}

func (s *pageScenario) changeOrderState(state string) error {
	if s.orderURL == "" {
		return fmt.Errorf("create an order before changing its state")
	}
	s.response = s.request(http.MethodPost, s.orderURL+"/"+state, nil)
	if s.response.Code != http.StatusSeeOther {
		return fmt.Errorf("order %s returned status %d: %s", state, s.response.Code, s.response.Body.String())
	}
	s.response = s.request(http.MethodGet, s.orderURL, nil)
	return nil
}

func (s *pageScenario) stockShowsAdjustment() error {
	var quantity int64
	if err := s.db.QueryRow(
		"SELECT quantity FROM inventory_balances WHERE warehouse_id=$1 AND product_id=$2",
		s.fixture.Warehouse,
		s.fixture.Product,
	).Scan(&quantity); err != nil {
		return fmt.Errorf("read stock balance: %w", err)
	}
	if quantity != s.stockAfter {
		return fmt.Errorf("stock after adjustment is %d, want %d", quantity, s.stockAfter)
	}
	return nil
}

func (s *pageScenario) stockReturnsToPreOrderLevel() error {
	var quantity int64
	if err := s.db.QueryRow(
		"SELECT quantity FROM inventory_balances WHERE warehouse_id=$1 AND product_id=$2",
		s.fixture.Warehouse,
		s.fixture.Product,
	).Scan(&quantity); err != nil {
		return fmt.Errorf("read stock after cancelling order: %w", err)
	}
	if quantity != s.stockAfter {
		return fmt.Errorf("stock after cancelling order is %d, want pre-order balance %d", quantity, s.stockAfter)
	}
	return nil
}

func (s *pageScenario) createBusinessRecord(resource string) error {
	sequence := pageScenarioCounter.Add(1)
	s.resource = resource
	s.display = fmt.Sprintf("BDD %s %d", resource, sequence)
	s.updated = s.display + " updated"
	s.fields = url.Values{}
	s.labelKey = "name"
	switch resource {
	case "categories", "brands", "tags":
		s.fields.Set("name", s.display)
	case "customers":
		s.labelKey = "full_name"
		s.fields.Set("email", fmt.Sprintf("bdd-customer-%d@example.test", sequence))
		s.fields.Set("full_name", s.display)
		s.fields.Set("status", "active")
	case "customer_addresses":
		s.labelKey = "recipient_name"
		s.fields.Set("customer_id", strconv.FormatInt(s.fixture.Customer, 10))
		s.fields.Set("recipient_name", s.display)
		s.fields.Set("phone", "0901234567")
		s.fields.Set("address_line", "BDD test address")
		s.fields.Set("city", "Ho Chi Minh City")
	case "warehouses":
		s.fields.Set("code", fmt.Sprintf("BDD-%d", sequence))
		s.fields.Set("name", s.display)
		s.fields.Set("status", "active")
	case "products":
		if err := s.db.QueryRow("INSERT INTO brands(name) VALUES($1) RETURNING id", fmt.Sprintf("BDD brand %d", sequence)).Scan(&s.brandID); err != nil {
			return fmt.Errorf("create product brand fixture: %w", err)
		}
		if err := s.db.QueryRow("INSERT INTO tags(name) VALUES($1) RETURNING id", fmt.Sprintf("BDD tag %d", sequence)).Scan(&s.tagID); err != nil {
			return fmt.Errorf("create product tag fixture: %w", err)
		}
		s.fields.Set("category_id", strconv.FormatInt(s.fixture.Category, 10))
		s.fields.Set("brand_id", strconv.FormatInt(s.brandID, 10))
		s.fields.Add("tags", strconv.FormatInt(s.tagID, 10))
		s.fields.Set("sku", fmt.Sprintf("BDD-%d", sequence))
		s.fields.Set("name", s.display)
		s.fields.Set("price_vnd", "125000")
		s.fields.Set("status", "active")
	default:
		return fmt.Errorf("unsupported business resource %q", resource)
	}

	s.response = s.request(http.MethodGet, "/"+resource+"/new", nil)
	if s.response.Code != http.StatusOK {
		return fmt.Errorf("open %s create form returned status %d", resource, s.response.Code)
	}
	s.response = s.request(http.MethodPost, "/"+resource, s.fields)
	if s.response.Code != http.StatusSeeOther {
		return fmt.Errorf("create %s returned status %d: %s", resource, s.response.Code, s.response.Body.String())
	}
	return s.findLatestRecordID()
}

func (s *pageScenario) productHasBrandAndTag() error {
	var categoryID, brandID, tagID int64
	if err := s.db.QueryRow("SELECT category_id,brand_id FROM products WHERE id=$1", s.recordID).Scan(&categoryID, &brandID); err != nil {
		return fmt.Errorf("read product category and brand: %w", err)
	}
	if err := s.db.QueryRow("SELECT tag_id FROM product_tags WHERE product_id=$1", s.recordID).Scan(&tagID); err != nil {
		return fmt.Errorf("read product tag: %w", err)
	}
	if categoryID != s.fixture.Category || brandID != s.brandID || tagID != s.tagID {
		return fmt.Errorf("product relations are category=%d brand=%d tag=%d, want category=%d brand=%d tag=%d", categoryID, brandID, tagID, s.fixture.Category, s.brandID, s.tagID)
	}
	return nil
}

func (s *pageScenario) findLatestRecordID() error {
	switch s.resource {
	case "categories", "brands", "tags", "customers", "customer_addresses", "warehouses", "products":
	default:
		return fmt.Errorf("unsupported business resource %q", s.resource)
	}
	return s.db.QueryRow("SELECT id FROM " + s.resource + " ORDER BY id DESC LIMIT 1").Scan(&s.recordID)
}

func (s *pageScenario) recordAppearsInList() error {
	path := "/" + s.resource + "?q=" + url.QueryEscape(s.display)
	s.response = s.request(http.MethodGet, path, nil)
	if s.response.Code != http.StatusOK || !strings.Contains(html.UnescapeString(s.response.Body.String()), s.display) {
		return fmt.Errorf("new %s record did not appear in the list (status %d)", s.resource, s.response.Code)
	}
	return nil
}

func (s *pageScenario) editBusinessRecord() error {
	path := fmt.Sprintf("/%s/%d", s.resource, s.recordID)
	s.response = s.request(http.MethodGet, path, nil)
	if s.response.Code != http.StatusOK {
		return fmt.Errorf("open %s detail returned status %d", s.resource, s.response.Code)
	}
	s.response = s.request(http.MethodGet, path+"/edit", nil)
	if s.response.Code != http.StatusOK {
		return fmt.Errorf("open %s edit form returned status %d", s.resource, s.response.Code)
	}
	s.fields.Set(s.labelKey, s.updated)
	s.response = s.request(http.MethodPost, path, s.fields)
	if s.response.Code != http.StatusSeeOther {
		return fmt.Errorf("update %s returned status %d: %s", s.resource, s.response.Code, s.response.Body.String())
	}
	s.response = s.request(http.MethodGet, path, nil)
	if s.response.Code != http.StatusOK || !strings.Contains(html.UnescapeString(s.response.Body.String()), s.updated) {
		return fmt.Errorf("updated %s record was not visible in its detail page", s.resource)
	}
	return nil
}

func (s *pageScenario) deleteBusinessRecord() error {
	path := fmt.Sprintf("/%s/%d", s.resource, s.recordID)
	s.response = s.request(http.MethodPost, path+"/delete", nil)
	if s.response.Code != http.StatusSeeOther {
		return fmt.Errorf("delete %s returned status %d", s.resource, s.response.Code)
	}
	s.response = s.request(http.MethodGet, path, nil)
	if s.response.Code != http.StatusNotFound {
		return fmt.Errorf("deleted %s detail returned status %d, want 404", s.resource, s.response.Code)
	}
	return nil
}

func (s *pageScenario) request(method, path string, values url.Values) *httptest.ResponseRecorder {
	if values == nil {
		values = url.Values{}
	}
	if method == http.MethodPost {
		values.Set("csrf", s.csrf)
	}
	request := httptest.NewRequest(method, path, strings.NewReader(values.Encode()))
	if method == http.MethodPost {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	request.AddCookie(&http.Cookie{Name: "catalog_session", Value: s.session})
	request.AddCookie(&http.Cookie{Name: "catalog_csrf", Value: s.csrf})
	s.response = httptest.NewRecorder()
	s.handler.ServeHTTP(s.response, request)
	return s.response
}

func TestPageFeatures(t *testing.T) {
	db := testutil.Database(t)
	fixture := testutil.Seed(t, db)
	suite := godog.TestSuite{
		ScenarioInitializer: func(ctx *godog.ScenarioContext) {
			s := &pageScenario{db: db, fixture: fixture, handler: newBusinessBDDHandler(db)}
			ctx.Step(`^I am signed in as a "([^"]+)"$`, s.signInAs)
			ctx.Step(`^I open the page "([^"]+)"$`, s.openPage)
			ctx.Step(`^the page should display "([^"]+)"$`, s.pageContains)
			ctx.Step(`^I add five units to the seeded product stock$`, s.adjustSeededStock)
			ctx.Step(`^I filter inventory by the seeded warehouse and product$`, s.filterInventoryForSeededRecords)
			ctx.Step(`^the inventory page should retain both filters$`, s.inventoryFiltersAreRetained)
			ctx.Step(`^I create a draft order for the seeded customer$`, s.createDraftOrder)
			ctx.Step(`^I filter orders for the seeded customer with status "([^"]+)"$`, s.filterOrdersForSeededCustomer)
			ctx.Step(`^I open the overview page$`, s.openOverview)
			ctx.Step(`^the overview should link to the new order$`, s.overviewLinksToNewOrder)
			ctx.Step(`^I create a draft order with a new delivery address for the seeded customer$`, s.createDraftOrderWithNewAddress)
			ctx.Step(`^the order should keep the new delivery address$`, func() error { return s.pageContains("BDD Recipient") })
			ctx.Step(`^I change the seeded product quantity to (\d+)$`, s.changeSeededProductQuantity)
			ctx.Step(`^the order should show quantity (\d+)$`, s.orderShowsQuantity)
			ctx.Step(`^I add the seeded product to the draft order$`, s.addSeededProductToOrder)
			ctx.Step(`^I preview the order invoice$`, s.previewOrderInvoice)
			ctx.Step(`^I (confirm|cancel) the order$`, s.changeOrderState)
			ctx.Step(`^stock should show the adjustment result$`, s.stockShowsAdjustment)
			ctx.Step(`^stock should return to its pre-order level$`, s.stockReturnsToPreOrderLevel)
			ctx.Step(`^I create a valid record in "([^"]+)"$`, s.createBusinessRecord)
			ctx.Step(`^the product should retain its selected category, brand and tag$`, s.productHasBrandAndTag)
			ctx.Step(`^the new record should appear in the list$`, s.recordAppearsInList)
			ctx.Step(`^I edit the new record$`, s.editBusinessRecord)
			ctx.Step(`^I delete the new record$`, s.deleteBusinessRecord)
		},
		Options: &godog.Options{Format: "pretty", Paths: []string{"features/pages.feature"}, TestingT: t},
	}
	if suite.Run() != 0 {
		t.Fatal("page feature scenarios failed")
	}
}
