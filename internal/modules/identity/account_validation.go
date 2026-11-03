package identity

import (
	"strings"
	"unicode/utf8"

	"catalog-desk/internal/web/shared"
)

func identityErrors(values map[string]string) map[string]string {
	errs := map[string]string{}
	for _, key := range []string{"full_name", "email"} {
		values[key] = strings.TrimSpace(values[key])
		if values[key] == "" {
			errs[key] = "This field is required."
		}
	}
	if utf8.RuneCountInString(values["full_name"]) > 120 {
		errs["full_name"] = "Use at most 120 characters."
	}
	res, _ := shared.ResourceByName("customers")
	validation := shared.ValidateFields(
		res,
		map[string]string{"email": values["email"], "full_name": values["full_name"], "status": "active"},
	)
	if v := validation["email"]; v != "" {
		errs["email"] = v
	}
	values["email"] = strings.ToLower(values["email"])
	return errs
}
func passwordError(value string) string {
	if utf8.RuneCountInString(value) < 12 || len(value) > 1024 {
		return "Use at least 12 characters and at most 1,024 bytes."
	}
	return ""
}
