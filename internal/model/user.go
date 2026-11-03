package model

import (
	"slices"
	"time"
)

// User is a safe account projection enriched with role permissions for HTTP use.
type User struct {
	permissionIndex   permissionIndex
	AuthorizationMode string
	Bindings          map[string]ResourcePermission
	// Roles retains grant provenance; Permissions is the deduplicated union.
	Roles                       []Role
	RoleCodes                   []string
	RoleName                    string
	Permissions                 []string
	ID                          int64
	Name, Email, Role, JobTitle string
	Locale, Theme               string
	Active                      bool
	LastLogin                   string
	CredentialVersion           time.Time
}

// HasPermission is the public gate: registered actions resolve their current
// binding/wildcard; other permission codes are checked as exact assigned grants.
func (u *User) HasPermission(code string) bool {
	if RegisteredAction(code) {
		return u.Allows(code)
	}
	return u.Can(code)
}

// Can is the exact-grant compatibility primitive, without action/binding resolution.
func (u *User) Can(permission string) bool {
	return u != nil && u.Active && u.permissionIndex.contains(u.Permissions, permission)
}

// Allows resolves only registered and bound actions. Legacy metadata never grants
// access in granular mode, even when old rows remain for history.
func (u *User) Allows(intent string) bool {
	return slices.ContainsFunc(u.matchingGrants(intent), u.Can)
}

// Account maps users including credentials; it is loaded only by repositories/services.
// Web handlers receive User instead, so password hashes are never exposed to templates.
type Account struct {
	RoleCodes                                                []string
	ID                                                       int64
	Name, Email, PasswordHash, Role, JobTitle, Locale, Theme string
	Active                                                   bool
	CreatedAt, UpdatedAt                                     time.Time
	LastLoginAt                                              *time.Time
}

func (a Account) User() User {
	return User{
		ID:                a.ID,
		Name:              a.Name,
		Email:             a.Email,
		Role:              a.Role,
		RoleCodes:         slices.Clone(a.RoleCodes),
		JobTitle:          a.JobTitle,
		Locale:            a.Locale,
		Theme:             a.Theme,
		Active:            a.Active,
		CredentialVersion: a.UpdatedAt,
	}
}
