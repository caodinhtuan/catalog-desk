package repository

import (
	"context"
	"database/sql"

	"catalog-desk/internal/cache"
	"catalog-desk/internal/model"
)

// TagRepository owns persistence for tags.
type TagRepository struct {
	DB    *sql.DB
	Cache *cache.Cache
}

func scanTag(row Scanner) (model.Tag, error) {
	var v model.Tag
	err := row.Scan(&v.ID, &v.Name, &v.CreatedAt, &v.UpdatedAt)
	return v, err
}
func (r TagRepository) Get(ctx context.Context, id int64) (model.Tag, error) {
	return scanTag(
		RecordQueryRow(
			ctx,
			r.DB,
			`SELECT id,name,created_at,updated_at
				FROM tags
				WHERE id=$1 AND `+
				ResourcePredicate(ctx, catalogTagsResource, false),
			id,
		),
	)
}
func (r TagRepository) List(ctx context.Context, q string, page, size int, order ...Sort) ([]model.Tag, error) {
	size = PageSize(size)
	page = max(1, min(page, 1000000))
	rows, err := RecordQuery(
		ctx,
		r.DB,
		`SELECT id,name,created_at,updated_at
				FROM tags
				WHERE `+catalogSearch(q, `name::text`)+` AND `+
			ResourcePredicate(ctx, catalogTagsResource, false)+
			" ORDER BY "+OrderBy(order, CatalogSortColumns("tags"), "id DESC", "id ASC")+
			" LIMIT $2 OFFSET $3",
		q,
		size+1,
		(page-1)*size,
	)
	if err != nil {
		return nil, err
	}
	return Collect(rows, scanTag)
}
func (r TagRepository) Count(ctx context.Context, q string) (int, error) {
	var n int
	err := RecordQueryRow(
		ctx,
		r.DB,
		"SELECT count(*) FROM tags WHERE "+catalogSearch(q, `name::text`)+" AND "+
			ResourcePredicate(ctx, catalogTagsResource, false),
		q,
	).Scan(&n)
	return n, err
}
func (r TagRepository) Save(ctx context.Context, v model.Tag) (int64, error) {
	ctx, tx, err := beginCatalogSave(ctx, r.DB, catalogTagsResource, v.ID)
	if err != nil {
		return 0, err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()

	var id int64
	if v.ID == 0 {
		err = RecordQueryRow(ctx, tx, "INSERT INTO tags (name) VALUES ($1) RETURNING id", v.Name).Scan(&id)
	} else {
		err = RecordQueryRow(
			ctx,
			tx,
			"UPDATE tags SET name=$1,updated_at="+TimestampSQL+" WHERE id=$2 AND "+
				ResourcePredicate(ctx, catalogTagsResource, false)+
				" RETURNING id",
			v.Name,
			v.ID,
		).Scan(&id)
	}
	if err != nil {
		return 0, err
	}

	return id, commitAndInvalidate(ctx, tx, r.Cache, "tags")
}

func (r TagRepository) Delete(ctx context.Context, id int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	ctx, err = RefreshBusinessAuthorization(ctx, tx, "catalog.tags:delete")
	if err != nil {
		return err
	}
	result, err := RecordExec(
		ctx,
		tx,
		"DELETE FROM tags WHERE id=$1 AND "+ResourcePredicate(ctx, catalogTagsResource, false),
		id,
	)
	if err = Affected(result, err); err != nil {
		return err
	}
	return commitAndInvalidate(ctx, tx, r.Cache, "tags")
}

const catalogTagsResource = "catalog.tags"
