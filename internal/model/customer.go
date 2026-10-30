package model

// Customer maps the customers table.
type Customer struct {
	BaseModeRecord
	Email    string
	FullName string
	Status   string
}
