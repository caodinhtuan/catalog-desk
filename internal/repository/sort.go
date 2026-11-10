package repository

// Sort contains a public column key and direction, never a SQL expression.
type Sort struct{ Column, Direction string }

func ParseSort(column, direction string, columns map[string]string) Sort {
	if columns[column] == "" {
		return Sort{}
	}
	if direction != "desc" {
		direction = "asc"
	}
	return Sort{Column: column, Direction: direction}
}

// OrderBy accepts SQL expressions only from code-owned column maps. Revalidate
// here as repositories also have callers outside HTTP. Ties use a unique key.
func OrderBy(order []Sort, columns map[string]string, fallback, tie string) string {
	if len(order) == 0 {
		return fallback
	}
	sort := ParseSort(order[0].Column, order[0].Direction, columns)
	if sort.Column == "" {
		return fallback
	}
	direction := " ASC"
	if sort.Direction == "desc" {
		direction = " DESC"
	}
	return columns[sort.Column] + direction + " NULLS LAST, " + tie
}

func CatalogSortColumns(resource string) map[string]string {
	columns := map[string]string{"id": "id"}
	switch resource {
	case "categories":
		columns["name"] = lowerNameSQL
		columns["description"] = "lower(description)"
	case "brands", "tags":
		columns["name"] = lowerNameSQL
	case "products":
		columns["category_id"] = "(SELECT lower(c.name) FROM categories c WHERE c.id=products.category_id)"
		columns["brand_id"] = "(SELECT lower(b.name) FROM brands b WHERE b.id=products.brand_id)"
		columns["sku"] = "lower(sku)"
		columns["name"] = lowerNameSQL
		columns["price_vnd"] = "price_vnd"
		columns["status"] = "status"
	case "customers":
		columns["email"] = "lower(email)"
		columns["full_name"] = "lower(full_name)"
		columns["status"] = "status"
	case "customer_addresses":
		columns["customer_id"] = "(SELECT lower(c.full_name) FROM customers c WHERE c.id=customer_addresses.customer_id)"
		for _, key := range []string{"recipient_name", "phone", "address_line", "city"} {
			columns[key] = "lower(" + key + ")"
		}
	case "warehouses":
		columns["code"] = "lower(code)"
		columns["name"] = lowerNameSQL
		columns["status"] = "status"
	}
	return columns
}

func UserSortColumns() map[string]string {
	return map[string]string{
		"name": "lower(full_name)",
		"roles": `lower(COALESCE((
						SELECT string_agg(r.name,', ' ORDER BY r.code)
						FROM user_roles ur
							JOIN roles r ON r.code=ur.role_code
						WHERE ur.user_id=users.id),''))`,
		"status": "CASE WHEN is_active THEN 'active' ELSE 'inactive' END", "last_login": "last_login_at",
	}
}
func RoleSortColumns() map[string]string {
	return map[string]string{
		"name":        "lower(r.name)",
		"permissions": "(SELECT count(*) FROM role_permissions rp WHERE rp.role_code=r.code)",
		"members":     "(SELECT count(*) FROM user_roles ur WHERE ur.role_code=r.code)",
	}
}
func PermissionSortColumns() map[string]string {
	return map[string]string{
		"name":  "lower(p.name)",
		"group": "lower(p.group_name)",
		"roles": "(SELECT count(*) FROM role_permissions rp WHERE rp.permission_code=p.code)",
	}
}

const lowerNameSQL = "lower(name)"
