package catalog

import (
	"context"
	"fmt"
	"strconv"

	"catalog-desk/internal/repository"
	"catalog-desk/internal/web/shared"
)

// resourceStore adapts typed persistence to shared HTML forms and tables.
// String maps exist only at this presentation boundary.
type resourceStore interface {
	List(context.Context, string, int, int, []shared.Field, repository.Sort) ([]shared.Row, int, error)
	get(context.Context, int64) (map[string]string, error)
	save(context.Context, int64, map[string]string, []int64) (int64, error)
	Delete(context.Context, int64) error
}
type typedRepository[T any] interface {
	List(context.Context, string, int, int, ...repository.Sort) ([]T, error)
	Count(context.Context, string) (int, error)
	Get(context.Context, int64) (T, error)
	Delete(context.Context, int64) error
}
type resourceAdapter[T any] struct {
	repo     typedRepository[T]
	encode   func(T) map[string]string
	decode   func(int64, map[string]string) (T, error)
	persist  func(context.Context, T, []int64) (int64, error)
	identity func(T) int64
}

func (a resourceAdapter[T]) List(
	ctx context.Context,
	q string,
	page, size int,
	fields []shared.Field,
	order repository.Sort,
) (
	[]shared.Row,
	int,
	error,
) {
	records, err := a.repo.List(ctx, q, page, size, order)
	if err != nil {
		return nil, 0, err
	}
	count, err := a.repo.Count(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	out := make([]shared.Row, 0, len(records))
	for _, v := range records {
		values := a.encode(v)
		cells := make([]string, len(fields))
		for i, f := range fields {
			cells[i] = values[f.Name]
		}
		out = append(out, shared.Row{ID: decimal(a.identity(v)), Cells: cells})
	}
	return out, count, nil
}
func (a resourceAdapter[T]) get(ctx context.Context, id int64) (map[string]string, error) {
	v, err := a.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return a.encode(v), nil
}
func (a resourceAdapter[T]) save(ctx context.Context, id int64, values map[string]string, tags []int64) (int64, error) {
	v, err := a.decode(id, values)
	if err != nil {
		return 0, err
	}
	return a.persist(ctx, v, tags)
}
func (a resourceAdapter[T]) Delete(ctx context.Context, id int64) error {
	return a.repo.Delete(ctx, id)
}
func (c *Controller) resourceStore(name string) (resourceStore, error) {
	switch name {
	case "categories":
		return c.categoryResource(), nil
	case "brands":
		return c.brandResource(), nil
	case "tags":
		return c.tagResource(), nil
	case "products":
		return c.productResource(), nil
	case "customers":
		return c.customerResource(), nil
	case "customer_addresses":
		return c.customerAddressResource(), nil
	case "warehouses":
		return c.warehouseResource(), nil
	}
	return nil, fmt.Errorf("unknown resource %q", name)
}
func (c *Controller) catalogList(
	ctx context.Context,
	table, q string,
	page, size int,
	order repository.Sort,
) ([]shared.Row, int, error) {
	store, err := c.resourceStore(table)
	if err != nil {
		return nil, 0, err
	}
	res, _ := shared.ResourceByName(table)
	return store.List(ctx, q, page, size, res.Fields, order)
}
func (c *Controller) catalogGet(ctx context.Context, table string, id int64) (map[string]string, error) {
	store, err := c.resourceStore(table)
	if err != nil {
		return nil, err
	}
	return store.get(ctx, id)
}
func (c *Controller) catalogSave(
	ctx context.Context,
	table string,
	id int64,
	values map[string]string,
	tags []int64,
) (int64, error) {
	store, err := c.resourceStore(table)
	if err != nil {
		return 0, err
	}
	return store.save(ctx, id, values, tags)
}
func (c *Controller) catalogDelete(ctx context.Context, table string, id int64) error {
	store, err := c.resourceStore(table)
	if err != nil {
		return err
	}
	return store.Delete(ctx, id)
}
func decimal(n int64) string { return strconv.FormatInt(n, 10) }
func nullableText(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
func nullableID(v *int64) string {
	if v == nil {
		return ""
	}
	return decimal(*v)
}
func textPointer(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}
func idPointer(v string) (*int64, error) {
	if v == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	return &n, err
}
