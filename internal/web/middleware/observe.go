package middleware

import (
	"bufio"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"

	"catalog-desk/internal/web/shared"
)

// Observe owns recovery and status logging outside security/session middleware.
// It never records request bodies, query strings, cookies, or panic payloads.
func Observe(log *slog.Logger, next http.Handler) http.Handler {
	return ObserveWithErrorLogger(log, log, next)
}

func ObserveWithErrorLogger(accessLog, errorLog *slog.Logger, next http.Handler) http.Handler {
	if accessLog == nil {
		accessLog = slog.Default()
	}
	if errorLog == nil {
		errorLog = accessLog
	}
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			id := shared.Token()
			r = r.WithContext(shared.WithRequestID(r.Context(), id))
			w.Header().Set("X-Request-ID", id)
			recorder := &responseRecorder{ResponseWriter: w}
			started := time.Now()
			defer func() {
				recovered := recover()
				abort := recoverResponse(recovered, recorder, r, errorLog, id)
				status := recorder.status
				if status == 0 {
					status = http.StatusOK
				}
				accessLog.Info(
					"HTTP request",
					"request_id",
					id,
					"method",
					r.Method,
					"path",
					r.URL.Path,
					"status",
					status,
					"duration",
					time.Since(started),
					"bytes",
					recorder.bytes,
				)
				if abort {
					panic(http.ErrAbortHandler)
				}
			}()
			next.ServeHTTP(recorder, r)
		},
	)
}

type responseRecorder struct {
	http.ResponseWriter
	status, bytes int
}

func (w *responseRecorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *responseRecorder) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	if status >= 100 && status < 200 && status != http.StatusSwitchingProtocols {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
func (w *responseRecorder) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(data)
	w.bytes += n
	return n, err
}
func (w *responseRecorder) FlushError() error {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return http.NewResponseController(w.ResponseWriter).Flush()
}
func (w *responseRecorder) Flush() { _ = w.FlushError() }
func (w *responseRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return http.NewResponseController(w.ResponseWriter).Hijack()
}
func (w *responseRecorder) Push(target string, opts *http.PushOptions) error {
	if pusher, ok := w.ResponseWriter.(http.Pusher); ok {
		return pusher.Push(target, opts)
	}
	return http.ErrNotSupported
}
func (w *responseRecorder) ReadFrom(reader io.Reader) (int64, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	var n int64
	var err error
	if readerFrom, ok := w.ResponseWriter.(io.ReaderFrom); ok {
		n, err = readerFrom.ReadFrom(reader)
	} else {
		n, err = io.Copy(struct{ io.Writer }{w.ResponseWriter}, reader)
	}
	w.bytes += int(n)
	return n, err
}

func recoverResponse(recovered any, recorder *responseRecorder, r *http.Request, errorLog *slog.Logger, id string) bool {
	abort := false
	if recovered != nil {
		if recovered == http.ErrAbortHandler {
			abort = true
		} else {
			errorLog.Error("request panicked", "request_id", id)
			if recorder.status == 0 {
				shared.RenderError(recorder, r, http.StatusInternalServerError)
			} else {
				abort = true
			}
		}
	}
	return abort
}
