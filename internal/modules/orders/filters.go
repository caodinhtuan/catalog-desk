package orders

import (
	"net/url"
	"strconv"
	"time"

	"catalog-desk/internal/repository"
)

// Filters uses an exclusive upper date bound. Repository compares UTC ISO text,
// matching the existing orders.created_at storage without casting the column.
type Filters struct {
	Sort                       repository.Sort
	Status                     string
	CustomerID                 int64
	CreatedFrom, CreatedBefore time.Time
}

func ParseFilters(values url.Values) (Filters, map[string]string) {
	f := Filters{Status: values.Get("status")}
	errs := map[string]string{}
	if f.Status != "" && f.Status != "draft" && f.Status != "confirmed" && f.Status != "cancelled" {
		errs["status"] = "Choose a valid order status."
	}
	if raw := values.Get("customer_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 1 {
			errs["customer_id"] = "Choose a valid customer."
		} else {
			f.CustomerID = id
		}
	}
	parseFilterDates(values, &f, errs)
	if !f.CreatedFrom.IsZero() && !f.CreatedBefore.IsZero() && f.CreatedFrom.After(f.CreatedBefore) {
		errs["created_to"] = "End date must be on or after start date."
	}
	if !f.CreatedBefore.IsZero() {
		f.CreatedBefore = f.CreatedBefore.AddDate(0, 0, 1)
	}
	return f, errs
}

func parseFilterDates(values url.Values, f *Filters, errs map[string]string) {
	zone := time.FixedZone("Asia/Ho_Chi_Minh", 7*60*60)
	for _, v := range []struct {
		key string
		out *time.Time
	}{{"created_from", &f.CreatedFrom}, {"created_to", &f.CreatedBefore}} {
		if raw := values.Get(v.key); raw != "" {
			date, err := time.ParseInLocation("2006-01-02", raw, zone)
			if err != nil {
				errs[v.key] = "Enter a valid date."
			} else {
				*v.out = date
			}
		}
	}
}
