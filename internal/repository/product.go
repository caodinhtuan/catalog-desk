package repository

import (
	"context"
	"database/sql"
	"fmt"

	"catalog-desk/internal/cache"
	"catalog-desk/internal/model"
)

// ProductRepository owns persistence for products.
type ProductRepository struct {
	DB    *sql.DB
	Cache *cache.Cache
}

func scanProduct(row Scanner) (model.Product, error) {
	var v model.Product
	err := row.Scan(
		&v.ID,
		&v.CategoryID,
		&v.BrandID,
		&v.SKU,
		&v.Name,
		&v.PriceVND,
		&v.Status,
		&v.CreatedAt,
		&v.UpdatedAt,
	)
	return v, err
}
func (r ProductRepository) Get(ctx context.Context, id int64) (model.Product, error) {
	return scanProduct(
		RecordQueryRow(
			ctx,
			r.DB,
			`SELECT id,category_id,brand_id,sku,name,price_vnd,status,created_at,updated_at 
				FROM products 
				WHERE id=$1 AND `+
				ResourcePredicate(ctx, catalogProductsResource, false),
			id,
		),
	)
}
func (r ProductRepository) List(ctx context.Context, q string, page, size int, order ...Sort) ([]model.Product, error) {
	size = PageSize(size)
	page = max(1, min(page, 1000000))
	rows, err := RecordQuery(
		ctx,
		r.DB,
		`SELECT id,category_id,brand_id,sku,name,price_vnd,status,created_at,updated_at 
				FROM products 
			WHERE `+
			catalogSearch(
				q,
				`category_id::text,brand_id::text,sku::text, name::text,price_vnd::text,status::text`,
			)+` AND `+
			ResourcePredicate(ctx, catalogProductsResource, false)+
			" ORDER BY "+OrderBy(order, CatalogSortColumns("products"), "id DESC", "id ASC")+
			" LIMIT $2 OFFSET $3",
		q,
		size+1,
		(page-1)*size,
	)
	if err != nil {
		return nil, err
	}
	return Collect(rows, scanProduct)
}
func (r ProductRepository) Count(ctx context.Context, q string) (int, error) {
	var n int
	err := RecordQueryRow(
		ctx,
		r.DB,
		`SELECT count(*) 
			FROM products
			WHERE `+
			catalogSearch(
				q,
				`category_id::text,brand_id::text,sku::text, name::text,price_vnd::text,status::text`,
			)+` AND `+
			ResourcePredicate(ctx, catalogProductsResource, false),
		q,
	).Scan(&n)
	return n, err
}
func (r ProductRepository) Save(ctx context.Context, v model.Product, tags []int64) (int64, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	permission := "catalog.products:create"
	if v.ID > 0 {
		permission = "catalog.products:update"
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
			`INSERT INTO products (category_id,brand_id,sku,name,price_vnd,status) 
					VALUES ($1,$2,$3,$4,$5,$6) 
					RETURNING id`,
			v.CategoryID,
			v.BrandID,
			v.SKU,
			v.Name,
			v.PriceVND,
			v.Status,
		).Scan(&id)
	} else {
		err = RecordQueryRow(
			ctx,
			tx,
			`UPDATE products 
					SET category_id=$1,
					    brand_id=$2,
					    sku=$3,
					    name=$4,
					    price_vnd=$5,
					    status=$6,
					    updated_at=`+TimestampSQL+
				` WHERE id=$7 AND `+
				ResourcePredicate(ctx, catalogProductsResource, false)+
				" RETURNING id",
			v.CategoryID,
			v.BrandID,
			v.SKU,
			v.Name,
			v.PriceVND,
			v.Status,
			v.ID,
		).Scan(&id)
	}
	if err != nil {
		return 0, err
	}

	if err = replaceProductTags(ctx, tx, id, tags); err != nil {
		return 0, err
	}
	return id, commitAndInvalidate(ctx, tx, r.Cache, "products")
}

func (r ProductRepository) Delete(ctx context.Context, id int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	ctx, err = RefreshBusinessAuthorization(ctx, tx, "catalog.products:delete")
	if err != nil {
		return err
	}
	result, err := RecordExec(
		ctx,
		tx,
		"DELETE FROM products WHERE id=$1 AND "+ResourcePredicate(ctx, catalogProductsResource, false),
		id,
	)
	if err = Affected(result, err); err != nil {
		return err
	}
	return commitAndInvalidate(ctx, tx, r.Cache, "products")
}

func (r Transaction) ProductForShare(ctx context.Context, id int64) (model.Product, error) {
	return scanProduct(
		RecordQueryRow(
			ctx,
			r.Tx,
			`SELECT id,category_id,brand_id,sku,name,price_vnd,status,created_at,updated_at 
					FROM products 
					WHERE id=$1 AND `+
				ResourcePredicate(ctx, catalogProductsResource, true)+
				" FOR SHARE",
			id,
		),
	)
}

func (r Transaction) SetOrderProductStatus(ctx context.Context, id, order int64, status string) error {
	if status != "active" && status != "inactive" {
		return fmt.Errorf("invalid product status")
	}
	result, err := RecordExec(
		ctx,
		r.Tx,
		`UPDATE products 
			SET status=$1,updated_at=`+TimestampSQL+` 
			WHERE id=$2 AND EXISTS (
									SELECT 1 
									FROM order_items 
									WHERE order_id=$3 AND product_id=$2) 
					AND `+
			ResourcePredicate(ctx, catalogProductsResource, false),
		status,
		id,
		order,
	)
	return Affected(result, err)
}
