package shared

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"catalog-desk/internal/repository"
)

type LookupBinding struct {
	Context, Permission string
	Resources           []string
	ActiveProducts      bool
}

var LookupBindings = []LookupBinding{
	{"order-read", "sales.orders:read", []string{"customers"}, false},
	{
		"order-create", "sales.orders:create",
		[]string{
			"customers",
			"warehouses",
			"customer_addresses",
		}, false,
	},
	{
		"order-update", "sales.orders:update",
		[]string{"products"}, true,
	},
	{
		"inventory-read", "inventory.stock:read",
		[]string{"warehouses", "products"}, false,
	},
	{
		"inventory-adjust", "inventory.stock:adjust",
		[]string{"warehouses", "products"}, false,
	},
	{
		"product-create", "catalog.products:create",
		[]string{"categories", "brands", "tags"}, false,
	},
	{
		"product-update", "catalog.products:update",
		[]string{"categories", "brands", "tags"}, false,
	},
	{
		"address-create", "catalog.customer_addresses:create",
		[]string{"customers"}, false,
	},
	{
		"address-update", "catalog.customer_addresses:update",
		[]string{"customers"}, false,
	},
}

func LookupURL(permission, resource string) string {
	for _, b := range LookupBindings {
		if b.Permission == permission {
			for _, r := range b.Resources {
				if r == resource {
					return "/lookups/" + b.Context + "/" + r
				}
			}
		}
	}
	return ""
}
func (p Page) LookupURL(resource string) string { return LookupURL(p.LookupIntent, resource) }
func (a *Base) BoundedOptions(ctx context.Context, name string, ids []string, parent int64, active bool) (
	[]Option,
	error,
) {
	if repository.ResourcePredicate(ctx, repository.RecordResource(name), true) != "TRUE" {
		return []Option{}, nil
	}
	return (repository.LookupRepository{DB: a.DB}).Initial(ctx, name, ids, parent, active)
}
func (a *Base) RegisterLookups(routes Routes) {
	for _, binding := range LookupBindings {
		for _, resource := range binding.Resources {
			routes.Protected(
				"GET /lookups/"+binding.Context+"/"+resource,
				binding.Permission,
				a.lookupHandler(binding, resource),
			)
		}
	}
}

func (a *Base) lookupHandler(binding LookupBinding, resource string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		req, bad := parseLookupRequest(r, binding.ActiveProducts)
		if bad {
			http.Error(w, "Invalid lookup request", http.StatusBadRequest)
			return
		}
		// Validation failures are client errors; DB errors retain the normal 500 path.
		if err := repository.ValidateLookup(resource, req); err != nil {
			http.Error(w, "Invalid lookup request", http.StatusBadRequest)
			return
		}
		result, err := (repository.LookupRepository{DB: a.DB}).Search(r.Context(), resource, req)
		if err != nil {
			a.Fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
}

func parseLookupRequest(r *http.Request, active bool) (repository.LookupRequest, bool) {
	q := r.URL.Query()
	req := repository.LookupRequest{
		Query:      q.Get("q"),
		Cursor:     q.Get("cursor"),
		ActiveOnly: active,
	}
	bad := false
	bad = invalidLookupKeys(q)
	if raw := q.Get("limit"); raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || n < 1 || n > 50 {
			bad = true
		}
		req.Limit = n
	}
	if raw := q.Get("customer_id"); raw != "" {
		n, e := strconv.ParseInt(raw, 10, 64)
		if e != nil || n < 1 {
			bad = true
		}
		req.CustomerID = n
	}
	if raw, exists := q["ids"]; exists {
		var invalid bool
		req.IDs, invalid = parseLookupIDs(raw[0])
		bad = bad || invalid
	}
	if len(req.Cursor) > 512 || len(req.IDs) > 50 || len(req.Query) > 800 {
		bad = true
	}

	return req, bad
}

func parseLookupIDs(raw string) ([]int64, bool) {
	var ids []int64
	bad := false
	for v := range strings.SplitSeq(raw, ",") {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			bad = true
		}
		ids = append(ids, n)
	}
	return ids, bad
}

func invalidLookupKeys(q url.Values) bool {
	bad := false
	for key, values := range q {
		if len(values) != 1 ||
			!strings.Contains("|q|limit|cursor|ids|customer_id|", "|"+key+"|") {
			bad = true
		}
	}
	return bad
}
