package model

// Product maps the products table.
type Product struct {
	BaseModeRecord
	CategoryID int64
	BrandID    *int64
	SKU        string
	Name       string
	PriceVND   int64
	Status     string
}
