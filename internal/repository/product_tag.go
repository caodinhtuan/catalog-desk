package repository

import (
	"context"
	"database/sql"
)

// replaceProductTags runs in the same transaction as the product save.
func replaceProductTags(ctx context.Context, tx *sql.Tx, id int64, tags []int64) error {
	if _, err := RecordExec(ctx, tx, "DELETE FROM product_tags WHERE product_id=$1", id); err != nil {
		return err
	}
	for _, tag := range tags {
		if _, err := RecordExec(
			ctx,
			tx,
			"INSERT INTO product_tags(product_id,tag_id) VALUES($1,$2) ON CONFLICT DO NOTHING",
			id,
			tag,
		); err != nil {
			return err
		}
	}
	return nil
}
func (r ProductRepository) Tags(ctx context.Context, id int64) ([]Option, error) {
	rows, err := RecordQuery(
		ctx,
		r.DB,
		"SELECT t.id::text,t.name FROM tags t JOIN product_tags pt ON pt.tag_id=t.id WHERE pt.product_id=$1 AND "+
			ResourcePredicate(ctx, catalogProductsResource, false)+
			" AND "+
			ResourcePredicate(ctx, catalogTagsResource, true)+
			" ORDER BY t.name",
		id,
	)
	if err != nil {
		return nil, err
	}
	return Collect(
		rows,
		func(row Scanner) (Option, error) { var v Option; err := row.Scan(&v.Value, &v.Label); return v, err },
	)
}
