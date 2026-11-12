package server

import (
	"net/http"

	"catalog-desk/internal/web/view"
)

func registerAssets(mux *http.ServeMux) {
	for _, asset := range []struct{ path, file, contentType string }{
		{"/favicon.ico", "favicon.ico", "image/vnd.microsoft.icon"},
		{"/static/favicon.ico", "favicon.ico", "image/vnd.microsoft.icon"},
		{"/static/favicon.svg", "favicon.svg", "image/svg+xml"},
		{"/static/app.css", "app.css", "text/css; charset=utf-8"},
		{"/static/app.js", "app.js", "text/javascript; charset=utf-8"},
		{"/static/invoice.js", "invoice.js", "text/javascript; charset=utf-8"},
	} {
		data := mustAsset(asset.file)
		mux.HandleFunc(
			"GET "+asset.path, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", asset.contentType)
				if r.Method != http.MethodHead {
					_, _ = w.Write(data)
				}
			},
		)
	}
}
func mustAsset(name string) []byte {
	data, err := view.Files.ReadFile("static/" + name)
	if err != nil {
		panic("missing embedded asset: " + name)
	}
	return data
}
