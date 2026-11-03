package catalog

import (
	"net/http"

	"catalog-desk/internal/web/shared"
)

// resourceRecord loads a CRUD record for either its detail or edit screen.
func (c *Controller) resourceRecord(w http.ResponseWriter, r *http.Request) (
	shared.Resource,
	int64,
	map[string]string,
	bool,
) {
	res, ok := getResource(w, r)
	if !ok {
		return res, 0, nil, false
	}
	id, err := shared.RequestID(r)
	if err != nil {
		shared.RenderError(w, r, http.StatusNotFound)
		return res, 0, nil, false
	}
	values, err := c.load(r.Context(), res, id)
	if c.ReadFailed(w, r, err) {
		return res, 0, nil, false
	}
	return res, id, values, true
}
