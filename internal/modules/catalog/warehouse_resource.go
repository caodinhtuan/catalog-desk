package catalog

import (
	"context"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
)

func warehouseValues(v model.Warehouse) map[string]string {
	return map[string]string{"code": v.Code, "name": v.Name, "status": v.Status}
}
func decodeWarehouse(id int64, values map[string]string) (model.Warehouse, error) {
	v := model.Warehouse{BaseModeRecord: model.BaseModeRecord{ID: id}}
	v.Code = values["code"]
	v.Name = values["name"]
	v.Status = values["status"]
	return v, nil
}
func (c *Controller) warehouseResource() resourceStore {
	repo := repository.WarehouseRepository{DB: c.DB, Cache: c.Cache}
	return resourceAdapter[model.Warehouse]{
		repo:     repo,
		encode:   warehouseValues,
		decode:   decodeWarehouse,
		identity: func(v model.Warehouse) int64 { return v.ID },
		persist: func(ctx context.Context, v model.Warehouse, tags []int64) (int64, error) {
			return repo.Save(
				ctx,
				v,
			)
		},
	}
}
