package model

// Category maps the categories table.
type Category struct {
	BaseModeRecord
	Name        string
	Description *string
}
