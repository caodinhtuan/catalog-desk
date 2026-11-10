package catalog

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"catalog-desk/internal/repository"
	"catalog-desk/internal/web/shared"
)

func getResource(w http.ResponseWriter, r *http.Request) (shared.Resource, bool) {
	res, ok := shared.ResourceByName(r.PathValue("resource"))
	if !ok {
		shared.RenderError(w, r, http.StatusNotFound)
	}
	return res, ok
}
func (c *Controller) List(w http.ResponseWriter, r *http.Request) {
	res, ok := getResource(w, r)
	if !ok {
		return
	}
	page, pageSize := shared.Pagination(r)
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	var headers []string
	for _, f := range res.Fields {
		headers = append(headers, f.Label)
	}
	p := shared.Page{Title: res.Title, Kind: "list", Resource: res, Headers: headers, Query: query}
	shared.InitSort(&p, r, repository.CatalogSortColumns(res.Name))
	records, count, err := c.catalogList(r.Context(), res.Name, query, page, pageSize, p.Sorting)
	if err != nil {
		c.Fail(w, r, err)
		return
	}
	p.Rows = records
	p.PageNumber, p.PageSize = page, pageSize
	p.Total = count
	p.Start = (page-1)*pageSize + 1
	p.End = (page-1)*pageSize + min(len(records), pageSize)
	if len(records) == 0 {
		p.Start = 0
		p.End = 0
	}
	if page > 1 {
		p.Previous = page - 1
	}
	if len(records) > pageSize {
		p.Rows = records[:pageSize]
		p.Next = page + 1
	}
	if err := c.populateReferenceLabels(r.Context(), res, &p); err != nil {
		c.Fail(w, r, err)
		return
	}
	c.Render(w, r, p, 200)
}

type formState struct {
	values  map[string]string
	errors  map[string]string
	message string
}

func (c *Controller) form(
	w http.ResponseWriter,
	r *http.Request,
	res shared.Resource,
	id string,
	state formState,
	status int,
) {
	values, errs, message := state.values, state.errors, state.message
	p := shared.Page{
		Title:        "New " + res.Singular,
		Kind:         "form",
		Resource:     res,
		ID:           id,
		Action:       "/" + res.Name,
		Error:        message,
		Errors:       errs,
		SelectedTags: map[string]bool{},
	}
	if len(errs) > 0 {
		p.Error = "Please correct the highlighted fields before saving."
	}
	if id != "" {
		p.Title = "Edit " + res.Singular
		p.Action += "/" + id
	}
	action := "create"
	if id != "" {
		action = "update"
	}
	p.LookupIntent = catalogResourcePrefix + res.Name + ":" + action
	if err := c.populateFormFields(r.Context(), res, values, errs, &p); err != nil {
		c.Fail(w, r, err)
		return
	}
	if err := c.populateProductTags(r, res, id, &p); err != nil {
		c.Fail(w, r, err)
		return
	}

	c.Render(w, r, p, status)
}
func (c *Controller) NewForm(w http.ResponseWriter, r *http.Request) {
	res, ok := getResource(w, r)
	if !ok {
		return
	}
	c.form(w, r, res, "", formState{values: map[string]string{"status": "active"}}, 200)
}
func (c *Controller) Edit(w http.ResponseWriter, r *http.Request) {
	res, id, values, ok := c.resourceRecord(w, r)
	if !ok {
		return
	}

	c.form(w, r, res, strconv.FormatInt(id, 10), formState{values: values}, 200)
}
func (c *Controller) load(ctx context.Context, res shared.Resource, id int64) (map[string]string, error) {
	return c.catalogGet(ctx, res.Name, id)
}
func (c *Controller) Create(w http.ResponseWriter, r *http.Request) { c.save(w, r, false) }
func (c *Controller) Update(w http.ResponseWriter, r *http.Request) { c.save(w, r, true) }
func (c *Controller) save(w http.ResponseWriter, r *http.Request, update bool) {
	res, ok := getResource(w, r)
	if !ok {
		return
	}
	var id int64
	var err error
	idText := ""
	if update {
		id, err = shared.RequestID(r)
		if err != nil {
			shared.RenderError(w, r, http.StatusNotFound)
			return
		}
		idText = strconv.FormatInt(id, 10)
	}
	values := map[string]string{}
	for _, f := range res.Fields {
		values[f.Name] = r.PostForm.Get(f.Name)
	}
	if len(r.PostForm["tags"]) > 50 {
		http.Error(w, "Choose at most 50 tags.", 422)
		return
	}
	errs := shared.ValidateFields(res, values)
	if len(errs) > 0 {
		c.form(w, r, res, idText, formState{values, errs, "Please check the highlighted fields."}, 422)
		return
	}
	tags, valid := parseProductTags(res.Name, r.PostForm["tags"])
	if !valid {
		c.form(w, r, res, idText, formState{values, nil, "Choose valid tags."}, 422)
		return
	}
	_, err = c.catalogSave(r.Context(), res.Name, id, values, tags)
	if shared.ScopedFailure(w, r, err) {
		return
	}
	if err != nil {
		c.form(w, r, res, idText, formState{values, constraintErrors(err, res), c.UserError(r, err)}, 422)
		return
	}
	shared.Redirect(w, r, "/"+res.Name, "saved")
}
func (c *Controller) Delete(w http.ResponseWriter, r *http.Request) {
	res, ok := getResource(w, r)
	if !ok {
		return
	}
	id, err := shared.RequestID(r)
	if err != nil {
		shared.RenderError(w, r, http.StatusNotFound)
		return
	}
	err = c.catalogDelete(r.Context(), res.Name, id)
	if shared.ScopedFailure(w, r, err) {
		return
	}
	if err != nil {
		values, e := c.load(r.Context(), res, id)
		if e != nil {
			c.Fail(w, r, e)
			return
		}
		c.form(w, r, res, strconv.FormatInt(id, 10), formState{values, nil, c.UserError(r, err)}, 409)
		return
	}
	shared.Redirect(w, r, "/"+res.Name, "deleted")
}

func constraintErrors(err error, res shared.Resource) map[string]string {
	out := map[string]string{}
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return out
	}
	for _, f := range res.Fields {
		if pg.ColumnName == f.Name || strings.HasPrefix(pg.ConstraintName, res.Name+"_"+f.Name+"_") {
			message := shared.UserError(err)
			if pg.Code == "23505" {
				switch f.Name {
				case "name":
					message = "This name is already in use."
				case "email":
					message = "This email address is already in use."
				case "sku":
					message = "This SKU is already in use."
				case "code":
					message = "This code is already in use."
				}
			}
			out[f.Name] = message
		}
	}
	return out
}

func (c *Controller) populateReferenceLabels(ctx context.Context, res shared.Resource, p *shared.Page) error {
	for i, f := range res.Fields {
		if f.Ref == "" || f.Ref == "status" {
			continue
		}
		{
			ids := make([]string, 0, len(p.Rows))
			for _, row := range p.Rows {
				ids = append(ids, row.Cells[i])
			}
			labels, err := (repository.ReferenceLabels{DB: c.DB}).ForIDs(ctx, f.Ref, ids)
			if err != nil {
				return err
			}

			for j := range p.Rows {
				if v, ok := labels[p.Rows[j].Cells[i]]; ok {
					p.Rows[j].Cells[i] = v
				}
			}
		}
	}
	return nil
}

func (c *Controller) populateFormFields(ctx context.Context, res shared.Resource, values, errs map[string]string, p *shared.Page) error {
	for _, f := range res.Fields {
		ff := shared.FormField{Field: f, Value: values[f.Name], Error: errs[f.Name]}
		if f.Kind == "select" {
			var opts []shared.Option
			var err error
			if f.Ref == "status" {
				opts = shared.StatusOptions()
			} else {
				opts, err = c.BoundedOptions(ctx, f.Ref, []string{values[f.Name]}, 0, false)
				ff.LookupURL = shared.LookupURL(p.LookupIntent, f.Ref)
			}
			if err != nil {
				return err
			}
			ff.Options = opts
		}
		p.Fields = append(p.Fields, ff)
	}
	return nil
}

func (c *Controller) populateProductTags(r *http.Request, res shared.Resource, id string, p *shared.Page) error {
	if res.Name != "products" {
		return nil
	}
	{
		if r.Method == "POST" {
			for _, t := range r.PostForm["tags"] {
				p.SelectedTags[t] = true
			}
		} else if id != "" {
			productID, err := strconv.ParseInt(id, 10, 64)
			if err != nil {
				return err
			}
			tags, err := (repository.ProductRepository{DB: c.DB, Cache: c.Cache}).Tags(r.Context(), productID)
			if err != nil {
				return err
			}
			for _, tag := range tags {
				p.SelectedTags[tag.Value] = true
			}
		}
	}
	{
		ids := []string{}
		for id := range p.SelectedTags {
			ids = append(ids, id)
		}
		var err error
		p.Tags, err = c.BoundedOptions(r.Context(), "tags", ids, 0, false)
		if err != nil {
			return err
		}
	}

	return nil
}

func parseProductTags(resource string, raw []string) ([]int64, bool) {
	var tags []int64
	if resource == "products" {
		for _, tag := range raw {
			n, e := strconv.ParseInt(tag, 10, 64)
			if e != nil || n < 1 {
				return nil, false
			}
			tags = append(tags, n)
		}
	}
	return tags, true
}
