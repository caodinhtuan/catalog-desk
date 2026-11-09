package repository

import (
	"context"
	"database/sql"

	"catalog-desk/internal/cache"
	"catalog-desk/internal/model"
)

// BrandRepository owns persistence for brands.
type BrandRepository struct {
	DB    *sql.DB
	Cache *cache.Cache
}

func scanBrand(row Scanner) (model.Brand, error) {
	var v model.Brand
	err := row.Scan(&v.ID, &v.Name, &v.CreatedAt, &v.UpdatedAt)
	return v, err
}
func (r BrandRepository) Get(ctx context.Context, id int64) (model.Brand, error) {
	return scanBrand(
		RecordQueryRow(
			ctx,
			r.DB,
			"SELECT id,name,created_at,updated_at FROM brands WHERE id=$1 AND "+
				ResourcePredicate(ctx, "catalog.brands", false),
			id,
		),
	)
}
func (r BrandRepository) List(ctx context.Context, q string, page, size int, order ...Sort) ([]model.Brand, error) {
	size = PageSize(size)
	page = max(1, min(page, 1000000))
	rows, err := RecordQuery(
		ctx,
		r.DB,
		`SELECT id,name,created_at,updated_at
				FROM brands 
				WHERE `+catalogSearch(q, `name::text`)+` AND `+
			ResourcePredicate(ctx, "catalog.brands", false)+
			" ORDER BY "+OrderBy(order, CatalogSortColumns("brands"), "id DESC", "id ASC")+
			" LIMIT $2 OFFSET $3",
		q,
		size+1,
		(page-1)*size,
	)
	if err != nil {
		return nil, err
	}
	return Collect(rows, scanBrand)
}
func (r BrandRepository) Count(ctx context.Context, q string) (int, error) {
	var n int
	err := RecordQueryRow(
		ctx,
		r.DB,
		`SELECT count(*) 
			FROM brands 
			WHERE `+catalogSearch(q, `name::text`)+` AND `+
			ResourcePredicate(ctx, "catalog.brands", false),
		q,
	).Scan(&n)
	return n, err
}
func (r BrandRepository) Save(ctx context.Context, v model.Brand) (int64, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func(tx *sql.Tx) {
		err := tx.Rollback()
		if err != nil {
		}
	}(tx)
	permission := "catalog.brands:create"
	if v.ID > 0 {
		permission = "catalog.brands:update"
	}
	ctx, err = RefreshBusinessAuthorization(ctx, tx, permission)
	if err != nil {
		return 0, err
	}

	var id int64
	if v.ID == 0 {
		err = RecordQueryRow(ctx, tx, "INSERT INTO brands (name) VALUES ($1) RETURNING id", v.Name).Scan(&id)
	} else {
		err = RecordQueryRow(
			ctx,
			tx,
			"UPDATE brands SET name=$1,updated_at="+TimestampSQL+" WHERE id=$2 AND "+
				ResourcePredicate(ctx, "catalog.brands", false)+
				" RETURNING id",
			v.Name,
			v.ID,
		).Scan(&id)
	}
	if err != nil {
		return 0, err
	}

	return id, commitAndInvalidate(ctx, tx, r.Cache, "brands")
}

func (r BrandRepository) Delete(ctx context.Context, id int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func(tx *sql.Tx) {
		err := tx.Rollback()
		if err != nil {
		}
	}(tx)
	ctx, err = RefreshBusinessAuthorization(ctx, tx, "catalog.brands:delete")
	if err != nil {
		return err
	}
	result, err := RecordExec(
		ctx,
		tx,
		"DELETE FROM brands WHERE id=$1 AND "+
			ResourcePredicate(ctx, "catalog.brands", false),
		id,
	)
	if err = Affected(result, err); err != nil {
		return err
	}
	return commitAndInvalidate(ctx, tx, r.Cache, "brands")
}
