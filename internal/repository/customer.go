package repository

import (
	"context"
	"database/sql"

	"catalog-desk/internal/cache"
	"catalog-desk/internal/model"
)

// CustomerRepository owns persistence for customers.
type CustomerRepository struct {
	DB    *sql.DB
	Cache *cache.Cache
}

func scanCustomer(row Scanner) (model.Customer, error) {
	var v model.Customer
	err := row.Scan(&v.ID, &v.Email, &v.FullName, &v.Status, &v.CreatedAt, &v.UpdatedAt)
	return v, err
}
func (r CustomerRepository) Get(ctx context.Context, id int64) (model.Customer, error) {
	return scanCustomer(
		RecordQueryRow(
			ctx,
			r.DB,
			"SELECT id,email,full_name,status,created_at,updated_at FROM customers WHERE id=$1 AND "+
				ResourcePredicate(ctx, catalogCustomersResource, false),
			id,
		),
	)
}
func (r CustomerRepository) List(ctx context.Context, q string, page, size int, order ...Sort) (
	[]model.Customer,
	error,
) {
	size = PageSize(size)
	page = max(1, min(page, 1000000))
	rows, err := RecordQuery(
		ctx,
		r.DB,
		`SELECT id,email,full_name,status,created_at,updated_at
				FROM customers 
				WHERE `+catalogSearch(q, `email::text,full_name::text,status::text`)+` AND `+
			ResourcePredicate(ctx, catalogCustomersResource, false)+
			" ORDER BY "+OrderBy(order, CatalogSortColumns("customers"), "id DESC", "id ASC")+
			" LIMIT $2 OFFSET $3",
		q,
		size+1,
		(page-1)*size,
	)
	if err != nil {
		return nil, err
	}
	return Collect(rows, scanCustomer)
}
func (r CustomerRepository) Count(ctx context.Context, q string) (int, error) {
	var n int
	err := RecordQueryRow(
		ctx,
		r.DB,
		`SELECT count(*) 
			FROM customers
			WHERE `+catalogSearch(q, `email::text,full_name::text,status::text`)+` AND `+
			ResourcePredicate(ctx, catalogCustomersResource, false),
		q,
	).Scan(&n)
	return n, err
}
func (r CustomerRepository) Save(ctx context.Context, v model.Customer) (int64, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	permission := "catalog.customers:create"
	if v.ID > 0 {
		permission = "catalog.customers:update"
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
			"INSERT INTO customers (email,full_name,status) VALUES ($1,$2,$3) RETURNING id",
			v.Email,
			v.FullName,
			v.Status,
		).Scan(&id)
	} else {
		err = RecordQueryRow(
			ctx,
			tx,
			"UPDATE customers SET email=$1,full_name=$2,status=$3,updated_at="+TimestampSQL+" WHERE id=$4 AND "+
				ResourcePredicate(ctx, catalogCustomersResource, false)+
				" RETURNING id",
			v.Email,
			v.FullName,
			v.Status,
			v.ID,
		).Scan(&id)
	}
	if err != nil {
		return 0, err
	}

	return id, commitAndInvalidate(ctx, tx, r.Cache, "customers")
}

func (r CustomerRepository) Delete(ctx context.Context, id int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	ctx, err = RefreshBusinessAuthorization(ctx, tx, "catalog.customers:delete")
	if err != nil {
		return err
	}
	result, err := RecordExec(
		ctx,
		tx,
		"DELETE FROM customers WHERE id=$1 AND "+
			ResourcePredicate(ctx, catalogCustomersResource, false),
		id,
	)
	if err = Affected(result, err); err != nil {
		return err
	}
	return commitAndInvalidate(ctx, tx, r.Cache, "customers")
}

func (r Transaction) CustomerForShare(ctx context.Context, id int64) (model.Customer, error) {
	return scanCustomer(
		RecordQueryRow(
			ctx,
			r.Tx,
			"SELECT id,email,full_name,status,created_at,updated_at FROM customers WHERE id=$1 AND "+
				ResourcePredicate(ctx, catalogCustomersResource, true)+
				" FOR SHARE",
			id,
		),
	)
}
