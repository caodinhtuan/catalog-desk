package shared

import (
	"fmt"
	"net/http"
	"net/url"

	"catalog-desk/internal/repository"
)

type SortHeader struct {
	Label, URL, Hint, Direction, AriaSort string
	Active, Numeric                       bool
}

func InitSort(p *Page, r *http.Request, columns map[string]string) {
	p.SortQuery = r.URL.Query()
	if r.Method == http.MethodPost {
		for _, key := range []string{"sort", "direction"} {
			if r.PostForm.Has(key) {
				p.SortQuery.Set(key, r.PostForm.Get(key))
			}
		}
	}
	p.Sorting = repository.ParseSort(p.SortQuery.Get("sort"), p.SortQuery.Get("direction"), columns)
	if p.PaginationFilters == nil {
		p.PaginationFilters = map[string]string{}
	}
	if p.Sorting.Column != "" {
		p.PaginationFilters["sort"] = p.Sorting.Column
		p.PaginationFilters["direction"] = p.Sorting.Direction
	} else {
		delete(p.PaginationFilters, "sort")
		delete(p.PaginationFilters, "direction")
	}
}

func (p Page) SortInputs() map[string]string {
	inputs := map[string]string{}
	for prefix, sort := range map[string]repository.Sort{"": p.Sorting, "role_": p.RoleSorting} {
		if sort.Column != "" {
			inputs[prefix+"sort"] = sort.Column
			inputs[prefix+"direction"] = sort.Direction
		}
	}
	return inputs
}

func (p Page) SortHeader(column, label string, numeric ...bool) SortHeader {
	return p.sortHeader(column, label, "", p.Sorting, len(numeric) > 0 && numeric[0])
}
func (p Page) RoleSortHeader(column, label string) SortHeader {
	return p.sortHeader(column, label, "role_", p.RoleSorting, false)
}
func (p Page) sortHeader(column, label, prefix string, sort repository.Sort, numeric bool) SortHeader {
	values := url.Values{}
	for key, list := range p.SortQuery {
		values[key] = append([]string(nil), list...)
	}
	for key, value := range p.PaginationFilters {
		if value != "" {
			values.Set(key, value)
		}
	}
	if p.PageSize > 0 {
		values.Set("page_size", fmt.Sprint(p.PageSize))
	}
	values.Del("page")
	direction := "asc"
	h := SortHeader{Label: p.T(label), Hint: p.T("Sort ascending"), AriaSort: "none", Numeric: numeric}
	if sort.Column == column {
		h.Active = true
		h.Direction = sort.Direction
		if sort.Direction == "asc" {
			h.AriaSort = "ascending"
			direction = "desc"
			h.Hint = p.T("Sort descending")
		} else {
			h.AriaSort = "descending"
			direction = ""
			h.Hint = p.T("Clear sorting")
		}
	}
	if direction == "" {
		values.Del(prefix + "sort")
		values.Del(prefix + "direction")
	} else {
		values.Set(prefix+"sort", column)
		values.Set(prefix+"direction", direction)
	}
	h.URL = "?" + values.Encode()
	return h
}

func (p Page) ClearSearchURL() string {
	values := url.Values{}
	for key, list := range p.SortQuery {
		values[key] = append([]string(nil), list...)
	}
	values.Del("q")
	values.Del("page")
	if p.PageSize > 0 {
		values.Set("page_size", fmt.Sprint(p.PageSize))
	}
	return "?" + values.Encode()
}
