package shared

import (
	"net/http"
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
