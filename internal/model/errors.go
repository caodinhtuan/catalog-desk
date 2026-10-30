package model

import "errors"

var (
	ErrCredentials         = errors.New("email or password is incorrect, or the account is unavailable")
	ErrThrottled           = errors.New("too many sign-in attempts. Please try again in 15 minutes")
	ErrForbidden           = errors.New("you do not have permission to perform this action")
	ErrLastAdmin           = errors.New("keep at least one active administrator. You cannot change your own role or disable your own account")
	ErrRole                = errors.New("choose a valid role")
	ErrRoleProtected       = errors.New("system roles cannot be deleted. Administrator permissions must be preserved")
	ErrRoleInUse           = errors.New("this role is assigned to team members. Reassign them before deleting it")
	ErrRoleDetails         = errors.New("enter a valid role code, name and permissions")
	ErrPermissionDetails   = errors.New("enter a valid permission code, name and group")
	ErrPermissionProtected = errors.New("system permissions cannot be deleted")
	ErrPermissionInUse     = errors.New("this permission is assigned to roles. Remove those assignments before deleting it")
)

// RuleError is a user-facing domain validation failure shared across features.
type RuleError struct{ Message string }

func (e *RuleError) Error() string { return e.Message }
