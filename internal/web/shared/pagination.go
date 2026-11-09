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

// PaginationPage is a bounded page-number control. Missing totals show the
// current page without inventing a last page.
type PaginationPage struct {
	Number       int
	Current, Gap bool
	URL          string
}

func (p Page) PaginationPages() []PaginationPage {
	current := max(1, p.PageNumber)
	if p.Total <= 0 || p.PageSize <= 0 {
		return []PaginationPage{{Number: current, Current: true}}
	}
	last := (p.Total + p.PageSize - 1) / p.PageSize
	if current > last {
		return []PaginationPage{{Number: current, Current: true}}
	}
	candidates := []int{1, current - 1, current, current + 1, last}
	if last <= 7 {
		candidates = nil
		for n := 1; n <= last; n++ {
			candidates = append(candidates, n)
		}
	}
	var pages []PaginationPage
	previous := 0
	for _, n := range candidates {
		if n < 1 || n > last || n <= previous {
			continue
		}
		if previous > 0 && n > previous+1 {
			pages = append(pages, PaginationPage{Gap: true})
		}
		pages = append(pages, PaginationPage{Number: n, Current: n == current, URL: p.PageURL(n)})
		previous = n
	}
	return pages
}

func (p Page) TotalPages() int {
	if p.PageSize <= 0 {
		return 1
	}
	return max(1, (p.Total+p.PageSize-1)/p.PageSize)
}

// PageChoices bounds HTML/options. Large datasets use a direct page input.
func (p Page) PageChoices() []int {
	total := p.TotalPages()
	if total > 100 {
		return nil
	}
	pages := make([]int, total)
	for i := range pages {
		pages[i] = i + 1
	}
	return pages
}
