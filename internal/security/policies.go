package security

import "regexp"

// The permission catalog is database-managed; this package validates syntax only.
var policyCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*:([a-z][a-z0-9_]*|\*)$`)

// ValidPolicyCode supports capacity.resource:action and legacy resource:action.
// Wildcards are accepted only for registered resources by the identity service.
func ValidPolicyCode(code string) bool {
	return len(code) <= 64 && policyCodePattern.MatchString(code)
}
