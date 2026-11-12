package orders

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"catalog-desk/internal/web/shared"
)

func (c *Controller) Invoice(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	id, err := shared.RequestID(r)
	if err != nil {
		shared.RenderError(w, r, http.StatusNotFound)
		return
	}
	invoice, err := (Repository{DB: c.DB}).Invoice(r.Context(), id)
	if shared.ScopedFailure(w, r, err) {
		return
	}
	if errors.Is(err, ErrInvoiceTotal) {
		slog.ErrorContext(r.Context(), "invoice validation failed", "order_id", id, "error", err)
		c.RenderInvoice(
			w,
			r,
			shared.Page{Error: "The order total does not match its items. Invoice printing is unavailable. Please contact an administrator."},
			http.StatusConflict,
		)
		return
	}
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	c.RenderInvoice(
		w,
		r,
		shared.Page{Title: "invoice-ORD-" + strconv.FormatInt(id, 10), Invoice: &invoice},
		http.StatusOK,
	)
}
