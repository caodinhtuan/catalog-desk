package catalog

import (
	"context"
	"strconv"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
)

func productValues(v model.Product) map[string]string {
	return map[string]string{
		"category_id": decimal(v.CategoryID),
		"brand_id":    nullableID(v.BrandID),
		"sku":         v.SKU,
		"name":        v.Name,
		"price_vnd":   decimal(v.PriceVND),
		"status":      v.Status,
	}
}
func decodeProduct(id int64, values map[string]string) (model.Product, error) {
	v := model.Product{BaseModeRecord: model.BaseModeRecord{ID: id}}
	categoryID, err := strconv.ParseInt(values["category_id"], 10, 64)
	if err != nil {
		return v, err
	}
	v.CategoryID = categoryID
	brandID, err := idPointer(values["brand_id"])
	if err != nil {
		return v, err
	}
	v.BrandID = brandID
	v.SKU = values["sku"]
	v.Name = values["name"]
	priceVND, err := strconv.ParseInt(values["price_vnd"], 10, 64)
	if err != nil {
		return v, err
	}
	v.PriceVND = priceVND
	v.Status = values["status"]
	return v, nil
}
func (c *Controller) productResource() resourceStore {
	repo := repository.ProductRepository{DB: c.DB, Cache: c.Cache}
	return resourceAdapter[model.Product]{
		repo:     repo,
		encode:   productValues,
		decode:   decodeProduct,
		identity: func(v model.Product) int64 { return v.ID },
		persist: func(ctx context.Context, v model.Product, tags []int64) (int64, error) {
			return repo.Save(ctx, v, tags)
		},
	}
}
