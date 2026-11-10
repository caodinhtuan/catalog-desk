package repository

import (
	"context"
	"database/sql"

	"catalog-desk/internal/model"
)

var recordTables = map[string]string{
	"categories":         catalogCategoriesResource,
	"brands":             catalogBrandsResource,
	"tags":               catalogTagsResource,
	"products":           catalogProductsResource,
	"customers":          catalogCustomersResource,
	"customer_addresses": catalogCustomerAddressesResource,
	"warehouses":         catalogWarehousesResource,
	"orders":             "sales.orders",
}

func RecordResource(table string) string { return recordTables[table] }
func ValidRecordResource(resource string) bool {
	for _, value := range recordTables {
		if value == resource {
			return true
		}
	}
	return false
}
func operationCode(ctx context.Context, resource string, lookup bool) string {
	_, intent, _ := model.Authorization(ctx)
	if model.ResourceOf(intent) == resource {
		return intent
	}
	if lookup && dependency(model.ResourceOf(intent), resource) {
		return intent
	}
	return resource + ":read"
}
func dependency(source, target string) bool {
	switch source {
	case catalogProductsResource:
		return target == catalogCategoriesResource || target == catalogBrandsResource || target == catalogTagsResource
	case catalogCustomerAddressesResource:
		return target == catalogCustomersResource
	case "sales.orders":
		return target == catalogCustomersResource || target == catalogCustomerAddressesResource ||
			target == catalogWarehousesResource || target == catalogProductsResource
	case "inventory.stock":
		return target == catalogWarehousesResource || target == catalogProductsResource
	}
	return false
}

// ResourcePredicate gates typed reads/writes and code-owned lookup dependencies by permission.
func ResourcePredicate(ctx context.Context, resource string, lookup bool) string {
	if !ValidRecordResource(resource) {
		return "FALSE"
	}
	return PermissionPredicate(ctx, operationCode(ctx, resource, lookup))
}
func PermissionPredicate(ctx context.Context, intent string) string {
	user, _, system := model.Authorization(ctx)
	if system {
		return "TRUE"
	}
	if user != nil && user.Active && user.ID > 0 && user.HasPermission(intent) {
		return "TRUE"
	}
	return "FALSE"
}

// RefreshBusinessAuthorization holds a shared permission lock until commit.
// Administrative grant changes take the exclusive lock with the same key.
func RefreshBusinessAuthorization(ctx context.Context, tx *sql.Tx, permission string) (context.Context, error) {
	return refreshAuthorization(ctx, tx, permission, false)
}
func RefreshProfileAuthorization(ctx context.Context, tx *sql.Tx) (context.Context, error) {
	return refreshAuthorization(ctx, tx, "identity.profile:update", true)
}
func refreshAuthorization(ctx context.Context, tx *sql.Tx, permission string, lockActor bool) (context.Context, error) {
	user, intent, system := model.Authorization(ctx)
	if system {
		return ctx, nil
	}
	if user == nil || !user.Active {
		return ctx, model.ErrForbidden
	}
	if permission == "" {
		permission = intent
	}
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock_shared(723951105)"); err != nil {
		return ctx, err
	}
	read := (SessionRepository{DB: tx}).Authorization
	if lockActor {
		read = (SessionRepository{DB: tx}).AuthorizationForUpdate
	}
	current, err := read(ctx, user.ID)
	if err != nil {
		return ctx, err
	}
	if !current.HasPermission(permission) {
		return ctx, model.ErrForbidden
	}
	return model.WithAuthorization(ctx, current, permission), nil
}

func RecordQuery(ctx context.Context, db DBTX, query string, args ...any) (*sql.Rows, error) {
	return db.QueryContext(ctx, query, args...)
}
func RecordQueryRow(ctx context.Context, db DBTX, query string, args ...any) *sql.Row {
	return db.QueryRowContext(ctx, query, args...)
}
func RecordExec(ctx context.Context, db DBTX, query string, args ...any) (sql.Result, error) {
	return db.ExecContext(ctx, query, args...)
}
func RecordPermission(ctx context.Context, resource string) string {
	return operationCode(ctx, resource, false)
}
func WithRecordPermission(ctx context.Context, code string) context.Context {
	user, _, system := model.Authorization(ctx)
	if system {
		return ctx
	}
	return model.WithAuthorization(ctx, user, code)
}

const catalogCustomerAddressesResource = "catalog.customer_addresses"

const catalogCustomersResource = "catalog.customers"

const catalogProductsResource = "catalog.products"

const catalogWarehousesResource = "catalog.warehouses"
