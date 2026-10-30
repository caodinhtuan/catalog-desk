package model

// InventoryBalance maps inventory_balances, keyed by warehouse and product.
type InventoryBalance struct {
	WarehouseID, ProductID, Quantity int64
	UpdatedAt                        string
}
