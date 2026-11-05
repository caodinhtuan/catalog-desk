package catalog

import (
	"context"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
)

func customerValues(v model.Customer) map[string]string {
	return map[string]string{"email": v.Email, "full_name": v.FullName, "status": v.Status}
}
func decodeCustomer(id int64, values map[string]string) (model.Customer, error) {
	v := model.Customer{BaseModeRecord: model.BaseModeRecord{ID: id}}
	v.Email = values["email"]
	v.FullName = values["full_name"]
	v.Status = values["status"]
	return v, nil
}
func (c *Controller) customerResource() resourceStore {
	repo := repository.CustomerRepository{DB: c.DB, Cache: c.Cache}
	return resourceAdapter[model.Customer]{
		repo:     repo,
		encode:   customerValues,
		decode:   decodeCustomer,
		identity: func(v model.Customer) int64 { return v.ID },
		persist:  func(ctx context.Context, v model.Customer, tags []int64) (int64, error) { return repo.Save(ctx, v) },
	}
}
