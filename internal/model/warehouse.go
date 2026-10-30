package model

// Warehouse maps the warehouses table.
type Warehouse struct {
	BaseModeRecord
	Code   string
	Name   string
	Status string
}
