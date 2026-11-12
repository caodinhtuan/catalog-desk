package shared

import (
	"bytes"
	"net/http"
	"strings"

	"catalog-desk/internal/i18n"
)

// RenderInvoice uses a standalone document without the admin shell or form data loading.
func (a *Base) RenderInvoice(w http.ResponseWriter, r *http.Request, p Page, status int) {
	p.Locale, _ = Preferences(r)
	p.Language = i18n.Language(p.Locale)
	p.Title = strings.TrimSpace(p.Title)
	if p.Title == "" {
		p.Title = "Invoice unavailable"
	}
	var body bytes.Buffer
	if err := templates.ExecuteTemplate(&body, "invoice-document", p); err != nil {
		a.Fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body.Bytes())
}

func (p Page) InvoiceMoney(value int64) string {
	formatted := Money(value)
	if p.Locale == "vi" || strings.HasPrefix(p.Locale, "vi-") {
		return strings.ReplaceAll(formatted, ",", ".")
	}
	return formatted
}
