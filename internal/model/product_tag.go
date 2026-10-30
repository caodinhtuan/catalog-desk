package model

import "time"

// ProductTag maps the many-to-many product_tags relation.
type ProductTag struct {
	ProductID, TagID int64
	CreatedAt        time.Time
}
