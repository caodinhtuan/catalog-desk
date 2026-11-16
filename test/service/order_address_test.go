package service_test

import (
	"catalog-desk/internal/model"
	"catalog-desk/internal/modules/orders"
	"catalog-desk/test/testutil"
	"context"
	"errors"
	"testing"
)

func TestDraftNewAddressAtomicityAndPermission(t *testing.T) {
	db := testutil.Database(t)
	f := testutil.Seed(t, db)
	s := orders.Service{DB: db}
	ctx := testutil.SystemContext()
	d := model.Draft{CustomerID: f.Customer, WarehouseID: f.Warehouse, NewAddress: &model.CustomerAddress{CustomerID: 999, RecipientName: " Recipient ", Phone: " 123 ", AddressLine: " New street ", City: " HCM "}}
	id, err := s.CreateDraft(ctx, d)
	must(t, err)
	var count int
	var name string
	must(t, db.QueryRow("SELECT recipient_name FROM orders WHERE id=$1", id).Scan(&name))
	if name != "Recipient" {
		t.Fatal("address not normalized")
	}
	must(t, db.QueryRow("SELECT count(*) FROM customer_addresses WHERE customer_id=$1 AND address_line='New street'", f.Customer).Scan(&count))
	if count != 1 {
		t.Fatal("address customer was not forced to selected customer")
	}
	// A failure after address INSERT must roll back the address and its outbox event.
	_, err = db.Exec(`CREATE OR REPLACE FUNCTION reject_test_order()
							RETURNS TRIGGER
							LANGUAGE plpgsql
							AS $$
							BEGIN
								RAISE EXCEPTION 'order rejected by test';
							END;
							$$;
							
							CREATE TRIGGER reject_test_order
							BEFORE INSERT ON orders
							FOR EACH ROW
							EXECUTE FUNCTION reject_test_order();`)
	must(t, err)
	var events int
	must(t, db.QueryRow("SELECT count(*) FROM cache_invalidation_outbox").Scan(&events))
	if _, err = s.CreateDraft(ctx, d); err == nil {
		t.Fatal("expected order insert failure")
	}
	var after int
	must(t, db.QueryRow("SELECT count(*) FROM cache_invalidation_outbox").Scan(&after))
	if after != events {
		t.Fatal("rollback retained invalidation event")
	}
	must(t, db.QueryRow("SELECT count(*) FROM customer_addresses WHERE address_line='New street'").Scan(&count))
	if count != 1 {
		t.Fatal("orphan address after order failure")
	}
	_, err = db.Exec("DROP TRIGGER reject_test_order ON orders; DROP FUNCTION reject_test_order()")
	must(t, err)
	// Actor may create orders, but must separately be allowed to create customer addresses.
	_, err = db.Exec(`INSERT INTO roles(code,name) VALUES('order_builder','Order builder');
							INSERT INTO role_permissions(role_code,permission_code) VALUES('order_builder','sales.orders:create')`)
	must(t, err)
	var userID int64
	must(t, db.QueryRow(`INSERT INTO users(full_name,email,password_hash,role)
							VALUES('Builder','builder@example.test','unused','viewer') 
							RETURNING id`).Scan(&userID))
	_, err = db.Exec("DELETE FROM user_roles WHERE user_id=$1", userID)
	must(t, err)
	_, err = db.Exec("INSERT INTO user_roles(user_id,role_code) VALUES($1,'order_builder')", userID)
	must(t, err)
	actor := model.WithAuthorization(context.Background(), &model.User{ID: userID, Active: true}, "sales.orders:create")
	if _, err = s.CreateDraft(actor, d); !errors.Is(err, model.ErrForbidden) {
		t.Fatalf("missing address-create permission: %v", err)
	}
	d.NewAddress = nil
	d.AddressID = f.Address
	if _, err = s.CreateDraft(actor, d); err != nil {
		t.Fatalf("existing address should require only orders-create: %v", err)
	}
}
