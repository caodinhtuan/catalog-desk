package shared

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/jackc/pgx/v5/pgconn"

	"catalog-desk/internal/cache"
	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
)

type Base struct {
	Cache       *cache.Cache
	DB          *sql.DB
	Logger      *slog.Logger
	ErrorLogger *slog.Logger
}

func (a *Base) Fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, cache.ErrBusy) {
		RenderError(w, r, http.StatusServiceUnavailable)
		return
	}
	a.logError(r, "request failed", err)
	RenderError(w, r, http.StatusInternalServerError)
}
func (a *Base) logError(r *http.Request, message string, err error) {
	log := a.ErrorLogger
	if log == nil {
		log = a.Logger
	}
	if log == nil {
		log = slog.Default()
	}
	log.Error(message, "request_id", RequestIDFromContext(r.Context()), "error", err)
}
func (a *Base) UserError(r *http.Request, err error) string {
	message := UserError(err)
	if message == "Unable to save changes. Please try again." {
		a.logError(r, "operation failed", err)
	}
	return message
}
func UserError(err error) string {
	if errors.Is(err, model.ErrCredentials) || errors.Is(err, model.ErrLastAdmin) || errors.Is(
		err,
		model.ErrForbidden,
	) {
		return err.Error()
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return "This value already exists. Use a different name, email, SKU, or code."
		case "23503":
			return "A related record is missing, or this record is still in use. Check its relationships before saving or deleting."
		case "23514", "23502", "22003":
			return "One or more values do not meet the database rules."
		}
	}
	var rule *model.RuleError
	if errors.As(err, &rule) {
		return rule.Error()
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "The requested record no longer exists."
	}

	return "Unable to save changes. Please try again."
}
func Redirect(w http.ResponseWriter, r *http.Request, path, notice string) {
	http.Redirect(w, r, path+"?notice="+url.QueryEscape(notice), http.StatusSeeOther)
}
func RequestID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, fmt.Errorf("invalid id")
	}
	return id, nil
}
func (a *Base) Options(ctx context.Context, name string) ([]Option, error) {
	if name == "status" {
		return []Option{{Value: "active", Label: "Active"}, {Value: "inactive", Label: "Inactive"}}, nil
	}
	return (repository.CatalogOptions{DB: a.DB, Cache: a.Cache}).List(ctx, name)
}
