package identity

import "catalog-desk/internal/model"

// Export domain error aliases for callers that use the identity service API.
var (
	ErrCredentials         = model.ErrCredentials
	ErrThrottled           = model.ErrThrottled
	ErrForbidden           = model.ErrForbidden
	ErrLastAdmin           = model.ErrLastAdmin
	ErrRole                = model.ErrRole
	ErrRoleProtected       = model.ErrRoleProtected
	ErrRoleInUse           = model.ErrRoleInUse
	ErrRoleDetails         = model.ErrRoleDetails
	ErrPermissionDetails   = model.ErrPermissionDetails
	ErrPermissionProtected = model.ErrPermissionProtected
	ErrPermissionInUse     = model.ErrPermissionInUse
)
