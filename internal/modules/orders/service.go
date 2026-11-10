package orders

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"catalog-desk/internal/cache"

	"catalog-desk/internal/model"
	"catalog-desk/internal/modules/inventory"
	"catalog-desk/internal/repository"
)

// Service owns order transactions and coordinates inventory/product repositories.
type Service struct {
	DB    *sql.DB
	Cache *cache.Cache
}

// CreateDraft copies the selected customer's address into the order snapshot.
func (s Service) CreateDraft(ctx context.Context, d model.Draft) (int64, error) {
	if d.CustomerID < 1 || d.WarehouseID < 1 || (d.AddressID < 1 && d.NewAddress == nil) {
		return 0, &model.RuleError{Message: "Choose a customer, warehouse and delivery address."}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	ctx, err = repository.RefreshBusinessAuthorization(ctx, tx, "sales.orders:create")
	if err != nil {
		return 0, err
	}

	if err := prepareDeliveryAddress(ctx, &d); err != nil {
		return 0, err
	}
	store := orderTx{repository.Transaction{Tx: tx}}
	id, err := createDraftRecord(ctx, store, &d)
	if err != nil {
		return 0, err
	}

	if err = tx.Commit(); err != nil {
		return 0, err
	}
	if d.NewAddress != nil {
		s.Cache.AfterCommit(ctx, "customer_addresses")
	}
	return id, nil
}
func total(ctx context.Context, tx *sql.Tx, id int64) error {
	store := orderTx{repository.Transaction{Tx: tx}}
	sum, err := store.OrderTotalText(ctx, id)
	if err != nil {
		return err
	}
	n, err := strconv.ParseInt(sum, 10, 64)
	if err != nil {
		return &model.RuleError{Message: "The order total exceeds the supported amount."}
	}
	return store.SetOrderTotal(ctx, id, n)
}

// SetItem sets an item's quantity; zero removes the item. Existing prices stay frozen.
func (s Service) SetItem(ctx context.Context, order, product, quantity int64) error {
	return s.setItem(ctx, order, product, quantity, false)
}

// UpdateItemQuantity edits an existing line with a strictly positive quantity.
// Zero-removal remains available through the separate add/update item workflow.
func (s Service) UpdateItemQuantity(ctx context.Context, order, product, quantity int64) error {
	if quantity <= 0 {
		return &model.RuleError{Message: "Quantity must be greater than zero."}
	}
	if quantity > 10000 {
		return &model.RuleError{Message: "Quantity cannot exceed 10,000."}
	}
	return s.setItem(ctx, order, product, quantity, true)
}
func (s Service) setItem(ctx context.Context, order, product, quantity int64, existingOnly bool) error {
	if product < 1 || quantity < 0 || quantity > 10000 {
		return &model.RuleError{Message: "Choose a product and a quantity between 0 and 10,000. Use 0 to remove an item."}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	ctx, err = repository.RefreshBusinessAuthorization(ctx, tx, "sales.orders:update")
	if err != nil {
		return err
	}

	store := orderTx{repository.Transaction{Tx: tx}}
	o, err := store.OrderForUpdate(ctx, order)
	if err != nil {
		return err
	}
	if o.Status != "draft" {
		return &model.RuleError{Message: "Only draft orders can be edited."}
	}
	err = saveOrderItem(ctx, store, order, product, quantity, existingOnly)
	if err != nil {
		return err
	}
	if err = total(ctx, tx, order); err != nil {
		return err
	}
	return tx.Commit()
}

// Transition serializes each order and locks balances in product order to avoid overselling.
func (s Service) Transition(ctx context.Context, id int64, target string) error {
	if target != "confirmed" && target != "cancelled" {
		return &model.RuleError{Message: "Unknown order transition."}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	permission := "sales.orders:confirm"
	if target == "cancelled" {
		permission = "sales.orders:cancel"
	}
	ctx, err = repository.RefreshBusinessAuthorization(ctx, tx, permission)
	if err != nil {
		return err
	}
	if err := transitionOrder(ctx, tx, id, target); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateOrderProduct saves catalog status and optional draft quantity atomically.
func (s Service) UpdateOrderProduct(ctx context.Context, order, product int64, status string, quantity *int64) error {
	if err := validateOrderProductQuantity(quantity); err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	// Rollback is harmless after commit; preserve the original transaction error.
	defer func() { _ = tx.Rollback() }()
	ctx, err = repository.RefreshBusinessAuthorization(ctx, tx, "sales.orders:update")
	if err != nil {
		return err
	}
	productCtx := repository.WithRecordPermission(ctx, "catalog.products:update")
	user, _, system := model.Authorization(productCtx)
	if !system && (user == nil || !user.HasPermission("catalog.products:update")) {
		return model.ErrForbidden
	}

	store := orderTx{repository.Transaction{Tx: tx}}
	o, err := store.OrderForUpdate(ctx, order)
	if err != nil {
		return err
	}
	if err := updateProductQuantity(ctx, tx, store, o, order, product, quantity); err != nil {
		return err
	}
	if err := store.SetOrderProductStatus(productCtx, product, order, status); err != nil {
		return err
	}
	return tx.Commit()
}

func prepareDeliveryAddress(ctx context.Context, d *model.Draft) error {
	if d.NewAddress != nil {
		user, _, system := model.Authorization(ctx)
		if !system && (user == nil || !user.HasPermission("catalog.customer_addresses:create")) {
			return model.ErrForbidden
		}
		if d.AddressID > 0 {
			return &model.RuleError{Message: "Choose an existing address or create a new address."}
		}
		a := *d.NewAddress
		for _, f := range []struct {
			value *string
			max   int
		}{{&a.RecipientName, 200}, {&a.Phone, 32}, {&a.AddressLine, 500}, {&a.City, 100}} {
			*f.value = strings.TrimSpace(*f.value)
			if *f.value == "" || utf8.RuneCountInString(*f.value) > f.max {
				return &model.RuleError{Message: "Enter valid recipient, phone, address and city for the new delivery address."}
			}
		}
		a.CustomerID = d.CustomerID
		d.NewAddress = &a
	}
	return nil
}

func saveOrderItem(ctx context.Context, store orderTx, order, product, quantity int64, existingOnly bool) error {
	var err error
	if quantity == 0 {
		err = store.DeleteOrderItem(ctx, order, product)
	} else {
		p, loadErr := store.ProductForShare(ctx, product)
		err = loadErr
		if err != nil {
			return err
		}
		if p.Status != "active" {
			return &model.RuleError{Message: "Only active products can be added to orders."}
		}
		if existingOnly {
			err = store.UpdateOrderItemQuantity(ctx, order, product, quantity)
		} else {
			err = store.SetOrderItem(
				ctx,
				model.OrderItem{
					OrderID:   order,
					ProductID: product,
					SKU:       p.SKU,
					Name:      p.Name,
					UnitPrice: p.PriceVND,
					Quantity:  quantity,
				},
			)
		}
	}
	return err
}

func validateConfirmationParties(ctx context.Context, store orderTx, o model.Order, target string) error {
	var err error
	if target == "confirmed" {
		c, loadErr := store.CustomerForShare(ctx, o.CustomerID)
		err = loadErr
		if err != nil {
			return err
		}
		if c.Status != "active" {
			return &model.RuleError{Message: "The customer must be active before confirmation."}
		}
		w, loadErr := store.WarehouseForShare(ctx, o.WarehouseID)
		err = loadErr
		if err != nil {
			return err
		}
		if w.Status != "active" {
			return &model.RuleError{Message: "The warehouse must be active before confirmation."}
		}
	}
	return nil
}

func transitionStock(ctx context.Context, store orderTx, stock inventory.Transaction, o model.Order, id int64, target string, lines []model.OrderItem) error {
	if target == "confirmed" || o.Status == "confirmed" {
		for _, l := range lines {
			if err := transitionStockLine(ctx, store, stock, o, id, target, l); err != nil {
				return err
			}
		}
	}
	return nil
}

func transitionStockLine(ctx context.Context, store orderTx, stock inventory.Transaction, o model.Order, id int64, target string, l model.OrderItem) error {
	var err error
	if target == "confirmed" {
		p, loadErr := store.ProductForShare(ctx, l.ProductID)
		err = loadErr
		if err != nil {
			return err
		}
		if p.Status != "active" {
			return &model.RuleError{Message: "All order products must be active before confirmation."}
		}
	}
	balance, loadErr := stock.BalanceForUpdate(ctx, o.WarehouseID, l.ProductID)
	err = loadErr
	if errors.Is(err, sql.ErrNoRows) {
		return &model.RuleError{Message: "Stock is not available for one or more items at this warehouse."}
	}
	if err != nil {
		return err
	}
	delta := l.Quantity
	kind := "order_cancel"
	if target == "confirmed" {
		if balance.Quantity < l.Quantity {
			return &model.RuleError{Message: "Insufficient stock. The order was not confirmed."}
		}
		delta = -l.Quantity
		kind = "order_confirm"
	} else if balance.Quantity > math.MaxInt64-delta {
		return &model.RuleError{Message: "Restoring stock would exceed the supported quantity."}
	}
	if err = stock.ChangeBalance(ctx, o.WarehouseID, l.ProductID, delta); err != nil {
		return err
	}
	if err = stock.AddMovement(
		ctx,
		model.InventoryMovement{
			WarehouseID: o.WarehouseID,
			ProductID:   l.ProductID,
			OrderID:     &id,
			Kind:        kind,
			Delta:       delta,
		},
	); err != nil {
		return err
	}
	return nil
}

func validateOrderProductQuantity(quantity *int64) error {
	if quantity != nil {
		if *quantity <= 0 {
			return &model.RuleError{Message: "Quantity must be greater than zero."}
		}
		if *quantity > 10000 {
			return &model.RuleError{Message: "Quantity cannot exceed 10,000."}
		}
	}
	return nil
}

func createDraftRecord(ctx context.Context, store orderTx, d *model.Draft) (int64, error) {
	c, err := store.CustomerForShare(ctx, d.CustomerID)
	if err != nil {
		return 0, err
	}
	if c.Status != "active" {
		return 0, &model.RuleError{Message: "Choose an active customer."}
	}
	w, err := store.WarehouseForShare(ctx, d.WarehouseID)
	if err != nil {
		return 0, err
	}
	if w.Status != "active" {
		return 0, &model.RuleError{Message: "Choose an active warehouse."}
	}
	if d.NewAddress != nil {
		d.AddressID, err = store.CreateDeliveryAddress(ctx, *d.NewAddress)
		if err != nil {
			return 0, err
		}
	}
	id, err := store.CreateOrder(ctx, *d)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, &model.RuleError{Message: "Choose a delivery address belonging to the selected customer."}
	}
	if err != nil {
		return 0, err
	}

	return id, nil
}

func transitionOrder(ctx context.Context, tx *sql.Tx, id int64, target string) error {
	store := orderTx{repository.Transaction{Tx: tx}}
	stock := inventory.Transaction{Tx: tx}
	o, err := store.OrderForUpdate(ctx, id)
	if err != nil {
		return err
	}
	if o.Status == target {
		return nil
	}
	if o.Status == "cancelled" {
		return &model.RuleError{Message: "Cancelled orders cannot be confirmed."}
	}
	if err := validateConfirmationParties(ctx, store, o, target); err != nil {
		return err
	}
	lines, err := store.OrderItems(ctx, id)
	if err != nil {
		return err
	}
	if target == "confirmed" && len(lines) == 0 {
		return &model.RuleError{Message: "Add at least one item before confirming the order."}
	}

	if err := transitionStock(ctx, store, stock, o, id, target, lines); err != nil {
		return err
	}
	if err = store.SetOrderStatus(ctx, id, target); err != nil {
		return err
	}
	return nil
}

func updateProductQuantity(ctx context.Context, tx *sql.Tx, store orderTx, o model.Order, order, product int64, quantity *int64) error {
	if quantity != nil {
		if o.Status != "draft" {
			return &model.RuleError{Message: "Only draft orders can be edited."}
		}
		if err := store.UpdateOrderItemQuantity(ctx, order, product, *quantity); err != nil {
			return err
		}
		if err := total(ctx, tx, order); err != nil {
			return err
		}
	}
	return nil
}
