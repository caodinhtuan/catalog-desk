package inventory

import (
	"context"
	"database/sql"
	"errors"
	"math"

	"catalog-desk/internal/model"
	"catalog-desk/internal/repository"
)

// Service coordinates balance and movement mutations on a single transaction.
type Service struct{ DB *sql.DB }

// Adjust locks the balance before changing it and records a retry-safe movement.
func (s Service) Adjust(ctx context.Context, warehouse, product, delta int64, key string) error {
	if warehouse < 1 || product < 1 || delta == 0 || delta > 1000000000 || delta < -1000000000 || len(key) < 16 || len(key) > 128 {
		return &model.RuleError{
			Message: "Choose a warehouse and product, a nonzero adjustment between -1,000,000,000 and 1,000,000,000, and a valid request key.",
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	ctx, err = repository.RefreshBusinessAuthorization(ctx, tx, "inventory.stock:adjust")
	if err != nil {
		return err
	}

	store := Transaction{Tx: tx}
	if err := validateAdjustmentParties(ctx, tx, warehouse, product); err != nil {
		return err
	}
	// Serialize retries for this warehouse/key, including requests for different products.
	if err = store.LockAdjustment(ctx, warehouse, key); err != nil {
		return err
	}
	movement, err := store.Adjustment(ctx, warehouse, key)
	if err == nil {
		if movement.ProductID != product || movement.Delta != delta {
			return &model.RuleError{Message: "This request key was already used for a different adjustment."}
		}
		return tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err := applyAdjustment(ctx, store, warehouse, product, delta, key); err != nil {
		return err
	}
	return tx.Commit()
}

func validateAdjustmentParties(ctx context.Context, tx *sql.Tx, warehouse, product int64) error {
	catalog := repository.Transaction{Tx: tx}
	w, err := catalog.WarehouseForShare(ctx, warehouse)
	if err != nil {
		return err
	}
	if w.Status != "active" {
		return &model.RuleError{Message: "Choose an active warehouse."}
	}
	p, err := catalog.ProductForShare(ctx, product)
	if err != nil {
		return err
	}
	if p.Status != "active" {
		return &model.RuleError{Message: "Choose an active product."}
	}
	return nil
}

func applyAdjustment(ctx context.Context, store Transaction, warehouse, product, delta int64, key string) error {
	var err error
	if err = store.EnsureBalance(ctx, warehouse, product); err != nil {
		return err
	}
	balance, err := store.BalanceForUpdate(ctx, warehouse, product)
	if err != nil {
		return err
	}
	if (delta < 0 && balance.Quantity < -delta) || (delta > 0 && balance.Quantity > math.MaxInt64-delta) {
		return &model.RuleError{Message: "The adjustment would make stock negative or exceed the supported quantity."}
	}
	if err = store.ChangeBalance(ctx, warehouse, product, delta); err != nil {
		return err
	}
	if err = store.AddMovement(
		ctx,
		model.InventoryMovement{
			WarehouseID:    warehouse,
			ProductID:      product,
			Kind:           "adjustment",
			Delta:          delta,
			IdempotencyKey: &key,
		},
	); err != nil {
		return err
	}
	return nil
}
