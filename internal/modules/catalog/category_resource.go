package catalog

import (
	"context"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
)

func categoryValues(v model.Category) map[string]string {
	return map[string]string{"name": v.Name, "description": nullableText(v.Description)}
}
func decodeCategory(id int64, values map[string]string) (model.Category, error) {
	v := model.Category{BaseModeRecord: model.BaseModeRecord{ID: id}}
	v.Name = values["name"]
	v.Description = textPointer(values["description"])
	return v, nil
}
func (c *Controller) categoryResource() resourceStore {
	repo := repository.CategoryRepository{DB: c.DB, Cache: c.Cache}
	return resourceAdapter[model.Category]{
		repo:     repo,
		encode:   categoryValues,
		decode:   decodeCategory,
		identity: func(v model.Category) int64 { return v.ID },
		persist:  func(ctx context.Context, v model.Category, tags []int64) (int64, error) { return repo.Save(ctx, v) },
	}
}
