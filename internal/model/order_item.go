package model

// OrderItem maps order_items. Names and prices are frozen order snapshots.
type OrderItem struct {
	OrderID, ProductID, Quantity, UnitPrice int64
	SKU, Name, Created                      string
}

// OrderLine adds the current product status for the order screen.
type OrderLine struct {
	OrderItem
	Status string
}
