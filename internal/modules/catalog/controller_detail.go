package catalog

import (
	"net/http"
	"strconv"

	"catalog-desk/internal/repository"
	"catalog-desk/internal/web/shared"
)

func (c *Controller) Detail(w http.ResponseWriter, r *http.Request) {
	res, id, values, ok := c.resourceRecord(w, r)
	if !ok {
		return
	}

	p := shared.Page{
		Title:    res.Singular + " details",
		Kind:     "detail",
		Resource: res,
		ID:       strconv.FormatInt(id, 10),
		Values:   values,
	}
	for _, f := range res.Fields {
		value := values[f.Name]
		if f.Ref != "" && f.Ref != "status" && value != "" {
			labels, e := (repository.ReferenceLabels{DB: c.DB}).ForIDs(r.Context(), f.Ref, []string{value})
			if e != nil {
				c.Fail(w, r, e)
				return
			}
			if label, ok := labels[value]; ok {
				value = label
			}

		}
		p.Fields = append(p.Fields, shared.FormField{Field: f, Value: value})
	}
	if res.Name == "products" {
		var e error
		p.Tags, e = (repository.ProductRepository{DB: c.DB, Cache: c.Cache}).Tags(r.Context(), id)
		if e != nil {
			c.Fail(w, r, e)
			return
		}
	}

	c.Render(w, r, p, 200)
}
