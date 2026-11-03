package shared

import (
	"bytes"
	"log"
	"net/http"

	"catalog-desk/internal/i18n"
)

type errorView struct {
	Status                                             int
	Locale, Theme, Direction, Title, Description, Path string
	Retry                                              bool
}

func (p errorView) T(key string) string { return i18n.Translate(p.Locale, key) }

// RenderError writes a localized HTTP error response without querying the database.
func RenderError(w http.ResponseWriter, r *http.Request, status int) {
	locale, theme := Preferences(r)
	p := errorView{
		Status:    status,
		Locale:    locale,
		Theme:     theme,
		Direction: i18n.Language(locale).Direction,
		Path:      r.URL.RequestURI(),
	}
	switch status {
	case http.StatusNotFound:
		p.Title = "Page not found"
		p.Description = "The page you are looking for does not exist or has been moved."
	case http.StatusMethodNotAllowed:
		p.Title = "Method not allowed"
		p.Description = "This page does not support the requested action."
	case http.StatusBadGateway:
		p.Title = "Connection interrupted"
		p.Description = "An upstream service returned an invalid response. Please try again shortly."
	case http.StatusServiceUnavailable:
		p.Title = "Temporarily unavailable"
		p.Description = "The service is temporarily unavailable. Please try again shortly."
		w.Header().Set("Retry-After", "60")
	case http.StatusGatewayTimeout:
		p.Title = "The request took too long"
		p.Description = "An upstream service did not respond in time. Please try again."
	default:
		p.Title = "Something went wrong"
		p.Description = "We could not complete your request. Please try again shortly."
	}
	// Retrying a failed POST using a GET link can land on a different operation.
	p.Retry = status >= 500 && (r.Method == http.MethodGet || r.Method == http.MethodHead)
	var body bytes.Buffer
	if err := templates.ExecuteTemplate(&body, "error-page", p); err != nil {
		log.Printf("error page rendering failed: %v", err)
		http.Error(w, http.StatusText(status), status)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, err := w.Write(body.Bytes())
		if err != nil {
			return
		}
	}
}

// RouteErrors ServeMux owns matching/path values and Allow headers. Only its unmatched
// 404/405 responses are replaced; redirects and matched handlers pass through.
func RouteErrors(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			_, pattern := mux.Handler(r)
			if pattern == "" {
				mux.ServeHTTP(&routeErrorWriter{ResponseWriter: w, request: r}, r)
				return
			}
			mux.ServeHTTP(w, r)
		},
	)
}

type routeErrorWriter struct {
	http.ResponseWriter
	request  *http.Request
	rendered bool
}

func (w *routeErrorWriter) WriteHeader(status int) {
	if status == http.StatusNotFound || status == http.StatusMethodNotAllowed {
		w.rendered = true
		RenderError(w.ResponseWriter, w.request, status)
		return
	}
	w.ResponseWriter.WriteHeader(status)
}
func (w *routeErrorWriter) Write(data []byte) (int, error) {
	if w.rendered {
		return len(data), nil
	}
	return w.ResponseWriter.Write(data)
}
