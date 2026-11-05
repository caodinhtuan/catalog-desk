package catalog

import (
	"context"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
)

func tagValues(v model.Tag) map[string]string { return map[string]string{"name": v.Name} }
func decodeTag(id int64, values map[string]string) (model.Tag, error) {
	v := model.Tag{BaseModeRecord: model.BaseModeRecord{ID: id}}
	v.Name = values["name"]
	return v, nil
}
func (c *Controller) tagResource() resourceStore {
	repo := repository.TagRepository{DB: c.DB, Cache: c.Cache}
	return resourceAdapter[model.Tag]{
		repo:     repo,
		encode:   tagValues,
		decode:   decodeTag,
		identity: func(v model.Tag) int64 { return v.ID },
		persist:  func(ctx context.Context, v model.Tag, tags []int64) (int64, error) { return repo.Save(ctx, v) },
	}
}
