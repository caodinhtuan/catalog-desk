package repository

import (
	"context"
	"database/sql"

	"catalog-desk/internal/cache"
	"catalog-desk/internal/model"
)

// CategoryRepository owns persistence for categories.
type CategoryRepository struct {
	DB    *sql.DB
	Cache *cache.Cache
}

func scanCategory(row Scanner) (model.Category, error) {
	var v model.Category
	err := row.Scan(&v.ID, &v.Name, &v.Description, &v.CreatedAt, &v.UpdatedAt)
	return v, err
}
func (r CategoryRepository) Get(ctx context.Context, id int64) (model.Category, error) {
	return scanCategory(
		RecordQueryRow(
			ctx,
			r.DB,
			"SELECT id,name,description,created_at,updated_at FROM categories WHERE id=$1 AND "+
				ResourcePredicate(ctx, catalogCategoriesResource, false),
			id,
		),
	)
}
func (r CategoryRepository) List(ctx context.Context, q string, page, size int, order ...Sort) (
	[]model.Category,
	error,
) {
	size = PageSize(size)
	page = max(1, min(page, 1000000))
	rows, err := RecordQuery(
		ctx,
		r.DB,
		`SELECT id,name,description,created_at,updated_at 
				FROM categories 
                WHERE `+catalogSearch(q, `name::text,description::text`)+` AND `+
			ResourcePredicate(ctx, catalogCategoriesResource, false)+
			" ORDER BY "+OrderBy(order, CatalogSortColumns("categories"), "id DESC", "id ASC")+
			" LIMIT $2 OFFSET $3",
		q,
		size+1,
		(page-1)*size,
	)
	if err != nil {
		return nil, err
	}
	return Collect(rows, scanCategory)
}
func (r CategoryRepository) Count(ctx context.Context, q string) (int, error) {
	var n int
	err := RecordQueryRow(
		ctx,
		r.DB,
		`SELECT count(*) FROM categories WHERE `+catalogSearch(q, `name::text,description::text`)+` AND `+
			ResourcePredicate(ctx, catalogCategoriesResource, false),
		q,
	).Scan(&n)
	return n, err
}
func (r CategoryRepository) Save(ctx context.Context, v model.Category) (int64, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	permission := "catalog.categories:create"
	if v.ID > 0 {
		permission = "catalog.categories:update"
	}
	ctx, err = RefreshBusinessAuthorization(ctx, tx, permission)
	if err != nil {
		return 0, err
	}

	var id int64
	if v.ID == 0 {
		err = RecordQueryRow(
			ctx,
			tx,
			"INSERT INTO categories (name,description) VALUES ($1,$2) RETURNING id",
			v.Name,
			v.Description,
		).Scan(&id)
	} else {
		err = RecordQueryRow(
			ctx,
			tx,
			`UPDATE categories SET name=$1,description=$2,updated_at=`+TimestampSQL+` WHERE id=$3 AND `+
				ResourcePredicate(ctx, catalogCategoriesResource, false)+
				" RETURNING id",
			v.Name,
			v.Description,
			v.ID,
		).Scan(&id)
	}
	if err != nil {
		return 0, err
	}

	return id, commitAndInvalidate(ctx, tx, r.Cache, "categories")
}

func (r CategoryRepository) Delete(ctx context.Context, id int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	ctx, err = RefreshBusinessAuthorization(ctx, tx, "catalog.categories:delete")
	if err != nil {
		return err
	}
	result, err := RecordExec(
		ctx,
		tx,
		"DELETE FROM categories WHERE id=$1 AND "+
			ResourcePredicate(ctx, catalogCategoriesResource, false),
		id,
	)
	if err = Affected(result, err); err != nil {
		return err
	}
	return commitAndInvalidate(ctx, tx, r.Cache, "categories")
}

const catalogCategoriesResource = "catalog.categories"
