package shared

import (
	"net/http"
	"net/url"
	"strconv"

	"catalog-desk/internal/repository"
)

func Pagination(r *http.Request) (int, int) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	page = max(1, min(page, 1000000))
	size, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	return page, repository.PageSize(size)
}
func (p Page) PageSizes() []int { return []int{10, 20, 50, 100} }

func (p Page) PageURL(page int) string {
	values := url.Values{"page": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(p.PageSize)}, "q": {p.Query}}
	for key, value := range p.PaginationFilters {
		if value != "" {
			values.Set(key, value)
		}
	}
	return "?" + values.Encode()
}
