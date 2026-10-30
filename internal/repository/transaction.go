package repository

import "database/sql"

// Transaction exposes object-specific operations on one caller-owned transaction.
// It never starts or commits an independent transaction.
type Transaction struct{ Tx *sql.Tx }
