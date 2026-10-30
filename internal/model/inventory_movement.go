package model

// InventoryMovement maps inventory_movements; OrderID and IdempotencyKey are nullable.
type InventoryMovement struct {
	ID, WarehouseID, ProductID, Delta int64
	OrderID                           *int64
	Kind, CreatedAt                   string
	IdempotencyKey                    *string
}
