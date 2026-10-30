package model

// BaseModeRecord contains the identity and UTC text timestamps stored by catalog tables.
// Timestamps remain strings because the existing schema stores these columns as TEXT.
type BaseModeRecord struct {
	ID                   int64
	CreatedAt, UpdatedAt string
}
