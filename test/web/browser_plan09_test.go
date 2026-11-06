package web_test

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"

	"catalog-desk/test/testutil"
)

// Opt-in real Chrome check; each invocation owns its PostgreSQL schema, server,
// Chrome profile and child process. No application database or browser profile.
func TestPlan09Browser(t *testing.T) {
	if os.Getenv("PLAN09_BROWSER") != "1" {
		t.Skip("set PLAN09_BROWSER=1 for real Chrome acceptance")
	}
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	if _, err := db.Exec(
		`INSERT INTO products(category_id,sku,name,price_vnd,status)
 				SELECT $1,
 				       'PAGE-'||lpad(n::text,4,'0'),
 				       'Page product '||n,
 				       100,
 				       'active' 
 				FROM generate_series(1,237) n`, f.Category,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		`INSERT INTO inventory_balances(warehouse_id,product_id,quantity) SELECT $1,id,7 FROM products`,
		f.Warehouse,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		`INSERT INTO customers(email,full_name,status)
				SELECT 'browser-'||n||'@example.test','Browser customer '||lpad(n::text,3,'0'),'active' 
				FROM generate_series(1,60) n;

			 	INSERT INTO customer_addresses(customer_id,recipient_name,phone,address_line,city)
			 	SELECT id,'Browser recipient','123','Browser address 060','HCM'
			 	FROM customers 
				 WHERE email='browser-60@example.test';

 				INSERT INTO categories(name) 
 				SELECT 'Browser category '||lpad(n::text,3,'0') 
 				FROM generate_series(1,60) n;

 				INSERT INTO tags(name) 
 				SELECT 'Browser tag '||lpad(n::text,3,'0') 
 				FROM generate_series(1,60) n`,
	); err != nil {
		t.Fatal(err)
	}
	b := authenticatedBrowser(t, db, "manager")
	srv := httptest.NewServer(b.h)
	defer srv.Close()
	cmd := exec.Command("node", "../browser/plan09.mjs")
	cmd.Env = append(
		os.Environ(),
		"PLAN09_BASE="+srv.URL,
		"PLAN09_SESSION="+b.session.Value,
		"PLAN09_CSRF="+b.cookie.Value,
		"PLAN09_CHROME_PROFILE="+t.TempDir(),
	)
	output, err := cmd.CombinedOutput()
	t.Log(string(output))
	if err != nil {
		t.Fatal(err)
	}
}
