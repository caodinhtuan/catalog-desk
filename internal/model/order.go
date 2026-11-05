// Package model defines persistent entities and explicitly named read projections.
package model

// Order maps orders. Address fields are the delivery snapshot, not the customer's current address.
type Order struct {
	ID, CustomerID, WarehouseID, Total                        int64
	Status, Recipient, Phone, Address, City, Created, Updated string
}

// OrderDetail enriches an order with customer and warehouse display names.
type OrderDetail struct {
	Order
	Customer, Warehouse string
}

// Draft is a create command, not a database row.
type Draft struct {
	CustomerID, WarehouseID, AddressID int64
	NewAddress                         *CustomerAddress
}
