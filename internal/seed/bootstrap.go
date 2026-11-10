package seed

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
	"catalog-desk/internal/security"
)

type BootstrapAdmin struct{ Name, Email, Password string }

// Bootstrap initializes a newly migrated database. It never changes an existing
// account's password/roles/status and never creates demonstration business data.
func Bootstrap(ctx context.Context, db *sql.DB, admin BootstrapAdmin) error {
	admin.Name = strings.TrimSpace(admin.Name)
	admin.Email = strings.ToLower(strings.TrimSpace(admin.Email))
	if err := validateBootstrapAdmin(admin); err != nil {
		return err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	if err = lockSeedIdentity(ctx, tx); err != nil {
		return err
	}
	var initialized bool
	if err = tx.QueryRowContext(
		ctx,
		`SELECT EXISTS(SELECT 1 FROM authorization_audit WHERE action='seed.bootstrap')`,
	).Scan(&initialized); err != nil {
		return err
	}
	if initialized {
		return validateBootstrapReplay(ctx, tx, admin.Email)
	}
	var users bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users)`).Scan(&users); err != nil {
		return err
	}
	if users {
		return fmt.Errorf("bootstrap requires a database with no users; existing accounts and grants were left unchanged")
	}
	if err = initializeRBAC(ctx, tx); err != nil {
		return err
	}
	hash, err := security.HashPassword(admin.Password)
	if err != nil {
		return err
	}
	id, err := (repository.UserRepository{DB: tx}).CreateID(
		ctx,
		model.Account{Name: admin.Name, Email: admin.Email, PasswordHash: hash, Role: "admin", Active: true},
	)
	if err != nil {
		return err
	}
	if err = (repository.UserRoleRepository{DB: tx}).Replace(ctx, id, []string{"admin"}); err != nil {
		return err
	}
	after, err := json.Marshal(
		struct {
			UserID int64        `json:"user_id"`
			Mode   string       `json:"mode"`
			Roles  []model.Role `json:"roles"`
		}{id, "granular", initialRoles()},
	)
	if err != nil {
		return err
	}
	// Credentials/hashes are never written into the audit payload.
	if err = (repository.AuthorizationAuditRepository{DB: tx}).Append(
		ctx,
		model.AuthorizationAudit{
			Action:    "seed.bootstrap",
			Resource:  "identity.rbac",
			Target:    admin.Email,
			Before:    json.RawMessage(`null`),
			After:     after,
			RequestID: "seed-bootstrap",
		},
	); err != nil {
		return err
	}
	return tx.Commit()
}

func validateBootstrapAdmin(admin BootstrapAdmin) error {
	address, err := mail.ParseAddress(admin.Email)
	if err != nil || address.Address != admin.Email || len(admin.Email) > 254 {
		return fmt.Errorf("BOOTSTRAP_ADMIN_EMAIL must be a valid email address")
	}
	if !utf8.ValidString(admin.Name) || utf8.RuneCountInString(admin.Name) < 1 ||
		utf8.RuneCountInString(admin.Name) > 120 {
		return fmt.Errorf("BOOTSTRAP_ADMIN_NAME must contain 1 to 120 characters")
	}
	if !utf8.ValidString(admin.Password) || utf8.RuneCountInString(admin.Password) < 15 ||
		len(admin.Password) > 1024 || strings.TrimSpace(admin.Password) == "" {
		return fmt.Errorf("BOOTSTRAP_ADMIN_PASSWORD must contain at least 15 characters and at most 1024 bytes")
	}
	return nil
}

func validateBootstrapReplay(ctx context.Context, tx *sql.Tx, email string) error {
	var err error
	// An exact replay is a no-op, even if an administrator has since edited grants.
	var same bool
	if err = tx.QueryRowContext(
		ctx,
		`SELECT EXISTS(SELECT 1 FROM authorization_audit WHERE action='seed.bootstrap' AND target_key=$1)`,
		email,
	).Scan(&same); err != nil {
		return err
	}
	if !same {
		return fmt.Errorf("bootstrap already completed for another account; manage users through the application")
	}
	return nil
}
