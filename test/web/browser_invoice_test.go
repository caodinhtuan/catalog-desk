package web_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"catalog-desk/test/testutil"
)

// Opt-in browser/PDF acceptance owns its DB schema, server and Chrome profile.
func TestOrderInvoiceBrowser(t *testing.T) {
	if os.Getenv("INVOICE_BROWSER") != "1" {
		t.Skip("set INVOICE_BROWSER=1 for Chrome/PDF acceptance")
	}
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	ids := map[string]int64{}
	for _, status := range []string{"draft", "confirmed", "cancelled", "empty", "many", "large"} {
		quantity := int64(2)
		if status == "empty" {
			quantity = 0
		}
		id := invoiceOrder(t, db, f, quantity)
		ids[status] = id
		if status == "confirmed" || status == "cancelled" {
			if _, err := db.Exec("UPDATE orders SET status=$1 WHERE id=$2", status, id); err != nil {
				t.Fatal(err)
			}
		}
	}
	for range 16 {
		invoiceOrder(t, db, f, 1)
	}
	if _, err := db.Exec(
		`INSERT INTO products(category_id,sku,name,price_vnd,status)
		SELECT $1,'INVOICE-'||lpad(n::text,3,'0'),'Cà phê tiếng Việt — Hàng kiểm tra '||lpad(n::text,3,'0'),100,'inactive'
		FROM generate_series(1,60) n`, f.Category,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		`INSERT INTO order_items(order_id,product_id,sku_snapshot,name_snapshot,unit_price_vnd,quantity)
		SELECT $1,id,sku,name||' '||repeat('Mô tả sản phẩm dài ',3),price_vnd,3 FROM products WHERE sku LIKE 'INVOICE-%'`,
		ids["many"],
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		`UPDATE orders SET total_vnd=(SELECT sum(quantity*unit_price_vnd) FROM order_items WHERE order_id=$1),
		address_line=repeat('Địa chỉ giao hàng rất dài tại Nguyễn Huệ ',5) WHERE id=$1`, ids["many"],
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		`UPDATE order_items SET quantity=1,unit_price_vnd=9223372036854775807 WHERE order_id=$1`,
		ids["large"],
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE orders SET total_vnd=9223372036854775807 WHERE id=$1`, ids["large"]); err != nil {
		t.Fatal(err)
	}
	b := authenticatedBrowser(t, db, "admin")
	srv := httptest.NewServer(b.h)
	defer srv.Close()
	artifacts := os.Getenv("INVOICE_ARTIFACT_DIR")
	if artifacts == "" {
		artifacts = t.TempDir()
	}
	if err := os.MkdirAll(artifacts, 0700); err != nil {
		t.Fatal(err)
	}
	artifacts, err := filepath.Abs(artifacts)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(ids)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", "../browser/invoice.mjs")
	cmd.Env = append(
		os.Environ(), "INVOICE_BASE="+srv.URL, "INVOICE_SESSION="+b.session.Value, "INVOICE_CSRF="+b.cookie.Value,
		"INVOICE_IDS="+string(data), "INVOICE_PROFILE="+t.TempDir(), "INVOICE_ARTIFACT_DIR="+artifacts,
	)
	output, err := cmd.CombinedOutput()
	t.Log(string(output))
	if err != nil {
		t.Fatal(fmt.Errorf("invoice browser acceptance: %w", err))
	}
}
