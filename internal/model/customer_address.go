package model

// CustomerAddress maps the customer_addresses table.
type CustomerAddress struct {
	BaseModeRecord
	CustomerID    int64
	RecipientName string
	Phone         string
	AddressLine   string
	City          string
}
