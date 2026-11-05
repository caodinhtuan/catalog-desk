package catalog

import (
	"context"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
)

func brandValues(v model.Brand) map[string]string { return map[string]string{"name": v.Name} }
func decodeBrand(id int64, values map[string]string) (model.Brand, error) {
	v := model.Brand{BaseModeRecord: model.BaseModeRecord{ID: id}}
	v.Name = values["name"]
	return v, nil
}
func (c *Controller) brandResource() resourceStore {
	repo := repository.BrandRepository{DB: c.DB, Cache: c.Cache}
	return resourceAdapter[model.Brand]{
		repo:     repo,
		encode:   brandValues,
		decode:   decodeBrand,
		identity: func(v model.Brand) int64 { return v.ID },
		persist:  func(ctx context.Context, v model.Brand, tags []int64) (int64, error) { return repo.Save(ctx, v) },
	}
}
