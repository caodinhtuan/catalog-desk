package model

// OrderInvoice is a read projection, not a separately issued accounting document.
// Seller/customer display names are current; delivery and item details are order snapshots.
type OrderInvoice struct {
	Order     OrderDetail
	Seller    WorkspaceSettings
	Lines     []InvoiceLine
	Previewed string
}

type InvoiceLine struct {
	OrderItem
	Number int
	Total  int64
}
