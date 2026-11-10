package seed

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/migrations"
)

// These are initial templates, not a synchronizer for administrator-managed grants.
// Business grants use concrete actions; the administrator receives the full registry.
func initialRoles() []model.Role {
	roles := []model.Role{
		{Code: "admin", Name: "Administrator", Description: "Workspace and access administration", System: true},
		{
			Code:        "manager",
			Name:        "Operations manager",
			Description: "Daily catalog, customer, order and stock operations; no deletion or access administration",
			System:      true,
		},
		{
			Code:        "viewer",
			Name:        "Member",
			Description: "Own profile only; business access requires an assigned role",
			System:      true,
		},
		{
			Code:        "catalog_editor",
			Name:        "Catalog editor",
			Description: "Maintain product catalog without deleting records",
		},
		{Code: "sales_operator", Name: "Sales operator", Description: "Customers, addresses and order processing"},
		{
			Code:        "inventory_operator",
			Name:        "Inventory operator",
			Description: "Read products and warehouses; adjust stock",
		},
		{Code: "auditor", Name: "Operations auditor", Description: "Read business data without modifying it"},
	}
	for i := range roles {
		for _, intent := range model.RegisteredActions() {
			allowed := initialRoleAllows(roles[i].Code, intent)
			if allowed {
				roles[i].Permissions = append(roles[i].Permissions, intent)
			}
		}
		// Existing admin-editor protection requires these exact legacy codes.
		// Granular mode ignores them when deciding executable actions.
		if roles[i].Code == "admin" {
			roles[i].Permissions = append(roles[i].Permissions, "read", "profile", "manage", "admin")
		}
	}
	return roles
}

// initializeRBAC is only called on a locked database with no users.
// Existing installations must use the audited RBAC UI, not reseed permissions.
func initializeRBAC(ctx context.Context, tx *sql.Tx) error {
	bindings, err := (repository.ResourcePermissionRepository{DB: tx}).Bindings(ctx)
	if err != nil {
		return err
	}
	actions := model.RegisteredActions()
	if len(bindings) != len(actions) {
		return fmt.Errorf("bootstrap requires the complete migrated action registry")
	}
	for _, b := range bindings {
		if !model.RegisteredAction(b.Intent()) || b.Permission != b.Intent() {
			return fmt.Errorf("bootstrap requires unchanged default action bindings")
		}
	}
	var custom bool
	if err = tx.QueryRowContext(
		ctx,
		`SELECT EXISTS(SELECT 1 FROM roles WHERE code NOT IN ('admin','manager','viewer'))`,
	).Scan(&custom); err != nil {
		return err
	}
	if custom {
		return fmt.Errorf("bootstrap refuses existing custom roles; configure access through the RBAC UI")
	}
	if _, err = tx.ExecContext(
		ctx,
		`DELETE FROM role_permissions WHERE role_code IN ('admin','manager','viewer')`,
	); err != nil {
		return err
	}
	// Remove only the unrelated sample codes shipped by migration 0001 on this
	// fresh database. Never remove user-defined permissions or rebind actions.
	obsolete := []string{
		"workspace:read",
		"workspace:update",
		"members:read",
		"members:create",
		"members:manage_admins",
		"members:manage_roles",
		"members:delete",
		"projects:create",
		"projects:read",
		"projects:update",
		"projects:archive",
		"tasks:create",
		"tasks:read",
		"tasks:update",
		"tasks:archive",
		"comments:read",
		"comments:create",
		"activities:read",
		"notifications:read",
		"notifications:mark_read",
	}
	if _, err = tx.ExecContext(
		ctx,
		`DELETE FROM permissions WHERE code=ANY($1::text[]) AND NOT system AND NOT EXISTS(SELECT 1 FROM resource_permissions WHERE permission_code=permissions.code)`,
		obsolete,
	); err != nil {
		return err
	}
	if err = insertInitialRoles(ctx, tx); err != nil {
		return err
	}
	// No users exist, so no legacy access is being changed by this initial mode.
	if _, err = tx.ExecContext(
		ctx,
		`UPDATE authorization_policy SET mode='granular',updated_at=now() WHERE singleton`,
	); err != nil {
		return err
	}
	_, err = tx.ExecContext(
		ctx,
		`UPDATE workspace_settings SET contact_email='' WHERE id=1 AND contact_email='hello@catalogdesk.demo'`,
	)
	return err
}

func lockSeedIdentity(ctx context.Context, tx *sql.Tx) error {
	// Same lock order as reset/migrations, then the exclusive runtime policy lock.
	for _, key := range []int64{723951103, 723951104, 723951105} {
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", key); err != nil {
			return err
		}
	}
	if err := migrations.RequireCurrentTx(ctx, tx); err != nil {
		return err
	}
	// Serialize public registration and direct account writes with fresh-bootstrap checks.
	_, err := tx.ExecContext(ctx, "LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE")
	return err
}

func initialRoleAllows(code, intent string) bool {
	resource, action, _ := strings.Cut(intent, ":")
	profile := resource == "identity.profile"
	business := strings.HasPrefix(
		resource,
		"catalog.",
	) || resource == "sales.orders" || resource == inventoryStockResource
	overview := resource == "workspace.dashboard"
	allowed := profile
	switch code {
	case "admin":
		allowed = true
	case "manager":
		allowed = profile || overview || (business && slices.Contains(
			[]string{
				"read",
				"create",
				"update",
				"confirm",
				"cancel",
				"adjust",
			}, action,
		))
	case "auditor":
		allowed = profile || overview || (business && action == "read")
	case "catalog_editor":
		catalog := slices.Contains(
			[]string{
				catalogProductsResource,
				"catalog.categories",
				"catalog.brands",
				"catalog.tags",
			}, resource,
		)
		allowed = profile || overview || (catalog && slices.Contains(
			[]string{"read", "create", "update"},
			action,
		))
	case "sales_operator":
		allowed = profile || overview || salesTemplateAllows(resource, action)
	case "inventory_operator":
		allowed = profile || overview || (resource == inventoryStockResource && slices.Contains(
			[]string{
				"read",
				"adjust",
			}, action,
		)) ||
			(action == "read" && slices.Contains([]string{catalogProductsResource, "catalog.warehouses"}, resource))
	}
	return allowed
}

func insertInitialRoles(ctx context.Context, tx *sql.Tx) error {
	var err error
	for _, role := range initialRoles() {
		if _, err = tx.ExecContext(
			ctx,
			`INSERT INTO roles(code,name,description,system) VALUES($1,$2,$3,$4)
   ON CONFLICT(code) DO UPDATE SET name=EXCLUDED.name,description=EXCLUDED.description`,
			role.Code,
			role.Name,
			role.Description,
			role.System,
		); err != nil {
			return err
		}
		for _, code := range role.Permissions {
			if _, err = tx.ExecContext(
				ctx,
				`INSERT INTO role_permissions(role_code,permission_code) VALUES($1,$2)`,
				role.Code,
				code,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func salesTemplateAllows(resource, action string) bool {
	customer := resource == "catalog.customers" || resource == "catalog.customer_addresses"
	return (resource == "sales.orders" && slices.Contains(
		[]string{
			"read",
			"create",
			"update",
			"confirm",
			"cancel",
		}, action,
	)) || (customer && slices.Contains([]string{"read", "create", "update"}, action)) ||
		(action == "read" && slices.Contains(
			[]string{
				catalogProductsResource,
				"catalog.warehouses",
				inventoryStockResource,
			}, resource,
		))
}

const inventoryStockResource = "inventory.stock"

const catalogProductsResource = "catalog.products"
