package repository

import (
	"context"
	"database/sql"

	"catalog-desk/internal/cache"
	"catalog-desk/internal/model"
)

// CustomerAddressRepository owns persistence for customer_addresses.
type CustomerAddressRepository struct {
	DB    *sql.DB
	Cache *cache.Cache
}

func scanCustomerAddress(row Scanner) (model.CustomerAddress, error) {
	var v model.CustomerAddress
	err := row.Scan(
		&v.ID,
		&v.CustomerID,
		&v.RecipientName,
		&v.Phone,
		&v.AddressLine,
		&v.City,
		&v.CreatedAt,
		&v.UpdatedAt,
	)
	return v, err
}
func (r CustomerAddressRepository) Get(ctx context.Context, id int64) (model.CustomerAddress, error) {
	return scanCustomerAddress(
		RecordQueryRow(
			ctx,
			r.DB,
			`SELECT id,customer_id,recipient_name,phone,address_line,city,created_at,updated_at 
			FROM customer_addresses
			WHERE id=$1 AND `+
				ResourcePredicate(ctx, catalogCustomerAddressesResource, false),
			id,
		),
	)
}
func (r CustomerAddressRepository) List(ctx context.Context, q string, page, size int, order ...Sort) (
	[]model.CustomerAddress,
	error,
) {
	size = PageSize(size)
	page = max(1, min(page, 1000000))
	rows, err := RecordQuery(
		ctx,
		r.DB,
		`SELECT id,customer_id,recipient_name,phone,address_line,city,created_at,updated_at 
				FROM customer_addresses 
				WHERE `+catalogSearch(
			q,
			`customer_id::text,recipient_name::text, phone::text,address_line::text,city::text`,
		)+` AND `+
			ResourcePredicate(ctx, catalogCustomerAddressesResource, false)+
			" ORDER BY "+OrderBy(
			order,
			CatalogSortColumns("customer_addresses"),
			"id DESC",
			"id ASC",
		)+" LIMIT $2 OFFSET $3",
		q,
		size+1,
		(page-1)*size,
	)
	if err != nil {
		return nil, err
	}
	return Collect(rows, scanCustomerAddress)
}
func (r CustomerAddressRepository) Count(ctx context.Context, q string) (int, error) {
	var n int
	err := RecordQueryRow(
		ctx,
		r.DB,
		`SELECT count(*) 
			FROM customer_addresses 
			WHERE `+
			catalogSearch(
				q,
				`customer_id::text,recipient_name::text, phone::text,address_line::text,city::text`,
			)+` AND `+ResourcePredicate(ctx, catalogCustomerAddressesResource, false),
		q,
	).Scan(&n)
	return n, err
}
func (r CustomerAddressRepository) Save(ctx context.Context, v model.CustomerAddress) (int64, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	permission := "catalog.customer_addresses:create"
	if v.ID > 0 {
		permission = "catalog.customer_addresses:update"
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
			`INSERT INTO customer_addresses (customer_id,recipient_name,phone,address_line,city) 
					VALUES ($1,$2,$3,$4,$5)
					 RETURNING id`,
			v.CustomerID,
			v.RecipientName,
			v.Phone,
			v.AddressLine,
			v.City,
		).Scan(&id)
	} else {
		err = RecordQueryRow(
			ctx,
			tx,
			`UPDATE customer_addresses 
					SET customer_id=$1,
					    recipient_name=$2,
					    phone=$3,
					    address_line=$4,
					    city=$5,
						updated_at=`+TimestampSQL+` 
				WHERE id=$6 AND `+
				ResourcePredicate(ctx, catalogCustomerAddressesResource, false)+
				" RETURNING id",
			v.CustomerID,
			v.RecipientName,
			v.Phone,
			v.AddressLine,
			v.City,
			v.ID,
		).Scan(&id)
	}
	if err != nil {
		return 0, err
	}

	return id, commitAndInvalidate(ctx, tx, r.Cache, "customer_addresses")
}

func (r CustomerAddressRepository) Delete(ctx context.Context, id int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	ctx, err = RefreshBusinessAuthorization(ctx, tx, "catalog.customer_addresses:delete")
	if err != nil {
		return err
	}
	result, err := RecordExec(
		ctx,
		tx,
		`DELETE FROM customer_addresses WHERE id=$1 AND `+
			ResourcePredicate(ctx, catalogCustomerAddressesResource, false),
		id,
	)
	if err = Affected(result, err); err != nil {
		return err
	}
	return commitAndInvalidate(ctx, tx, r.Cache, "customer_addresses")
}
