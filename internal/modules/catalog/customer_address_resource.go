package catalog

import (
	"context"
	"strconv"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
)

func customerAddressValues(v model.CustomerAddress) map[string]string {
	return map[string]string{
		"customer_id":    decimal(v.CustomerID),
		"recipient_name": v.RecipientName,
		"phone":          v.Phone,
		"address_line":   v.AddressLine,
		"city":           v.City,
	}
}
func decodeCustomerAddress(id int64, values map[string]string) (model.CustomerAddress, error) {
	v := model.CustomerAddress{BaseModeRecord: model.BaseModeRecord{ID: id}}
	customerID, err := strconv.ParseInt(values["customer_id"], 10, 64)
	if err != nil {
		return v, err
	}
	v.CustomerID = customerID
	v.RecipientName = values["recipient_name"]
	v.Phone = values["phone"]
	v.AddressLine = values["address_line"]
	v.City = values["city"]
	return v, nil
}
func (c *Controller) customerAddressResource() resourceStore {
	repo := repository.CustomerAddressRepository{DB: c.DB, Cache: c.Cache}
	return resourceAdapter[model.CustomerAddress]{
		repo:     repo,
		encode:   customerAddressValues,
		decode:   decodeCustomerAddress,
		identity: func(v model.CustomerAddress) int64 { return v.ID },
		persist: func(ctx context.Context, v model.CustomerAddress, tags []int64) (int64, error) {
			return repo.Save(ctx, v)
		},
	}
}
