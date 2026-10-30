-- Transaction is owned by the Go seeder; do not add BEGIN/COMMIT here.
-- =========================================================
-- 1. CATEGORIES
-- =========================================================

INSERT INTO categories (name, description)
SELECT format('Demo category %s', lpad(n::text, 3, '0')),
       (ARRAY[
            'Coffee and tea',
        'Home essentials',
        'Office supplies',
        'Outdoor equipment'
            ])[1 + ((n - 1) % 4)]
FROM generate_series(1, 72) AS series(n)
ON CONFLICT DO NOTHING;


-- =========================================================
-- 2. BRANDS
-- =========================================================

INSERT INTO brands (name)
SELECT format('Demo brand %s', lpad(n::text, 3, '0'))
FROM generate_series(1, 32) AS series(n) ON CONFLICT DO NOTHING;


-- =========================================================
-- 3. TAGS
-- =========================================================

INSERT INTO tags (name)
SELECT format(
               'Demo %s %s',
               (ARRAY['Premium', 'Seasonal', 'Popular', 'New']) [ 1 + ((n - 1) % 4)],
               lpad(n::text, 3, '0')
       )
FROM generate_series(1, 36) AS series(n) ON CONFLICT DO NOTHING;


-- =========================================================
-- 4. PRODUCTS
-- =========================================================

INSERT INTO products (category_id,
                      brand_id,
                      sku,
                      name,
                      price_vnd,
                      status)
SELECT c.id,
       CASE
           WHEN s.n % 5 = 0 THEN NULL
           ELSE b.id
           END,
       format('DEMO-%s', lpad(s.n::text, 4, '0')),
       format(
               '%s %s',
               (ARRAY[
                    'Coffee beans',
                'Green tea',
                'Desk lamp',
                'Notebook',
                'Travel mug',
                'Storage basket'
                    ])[ 1 + ((s . n - 1) % 6)],
               lpad(s.n::text, 3, '0')
       ),
       CASE
           WHEN s.n % 17 = 0 THEN 0
           ELSE 25000 + s.n * 3500
           END,
       CASE
           WHEN s.n % 9 = 0 THEN 'inactive'
           ELSE 'active'
           END
FROM generate_series(1, 180) AS s(n)
         JOIN categories c
              ON c.name = format(
                      'Demo category %s',
                      lpad((1 + ((s.n - 1) % 72))::text, 3, '0')
                          )
         LEFT JOIN brands b
                   ON b.name = format(
                           'Demo brand %s',
                           lpad((1 + ((s.n - 1) % 32))::text, 3, '0')
                               )
ON CONFLICT DO NOTHING;


-- =========================================================
-- 5. PRODUCT TAGS
-- Each demo product gets two deterministic tags.
-- =========================================================

INSERT INTO product_tags (product_id, tag_id)
SELECT p.id,
       t.id
FROM generate_series(1, 180) AS ps(n)
         CROSS JOIN generate_series(1, 2) AS ts(slot)
         JOIN products p
              ON p.sku = format('DEMO-%s', lpad(ps.n::text, 4, '0'))
         JOIN tags t
              ON t.name = format(
                      'Demo %s %s',
                      (ARRAY['Premium', 'Seasonal', 'Popular', 'New']) [ 1 + ((1 + ((ps . n + ts . slot - 3) % 36) - 1)
                       % 4)],
                      lpad(
                              (1 + ((ps.n + ts.slot - 3) % 36))::text,
            3,
            '0'
        )
                          )
ON CONFLICT DO NOTHING;


-- =========================================================
-- 6. CUSTOMERS
-- =========================================================

INSERT INTO customers (email, full_name, status)
SELECT format(
               'customer.%s@example.test',
               lpad(n::text, 4, '0')
       ),
       format(
               '%s %s',
               (ARRAY[
                    'Nguyen', 'Tran', 'Le', 'Pham', 'Hoang',
                'Vo', 'Dang', 'Bui', 'Do', 'Ngo',
                'Duong', 'Ly', 'Truong', 'Dinh'
                    ])[ 1 + ((n - 1) % 14)],
               (ARRAY[
                    'Anh', 'Bao', 'Chi', 'Dung', 'Giang',
                'Hai', 'Hanh', 'Hieu', 'Hung', 'Khanh',
                'Linh', 'Long', 'Mai', 'Minh', 'Nam',
                'Ngoc', 'Phong', 'Phuc', 'Quan', 'Son',
                'Thao', 'Trang', 'Tuan', 'Vy'
                    ])[ 1 + ((n - 1) % 24)]
       ),
       CASE
           WHEN n % 20 = 0 THEN 'inactive'
           ELSE 'active'
           END
FROM generate_series(1, 84) AS series(n) ON CONFLICT DO NOTHING;


-- =========================================================
-- 7. CUSTOMER ADDRESSES
-- =========================================================

INSERT INTO customer_addresses (customer_id,
                                recipient_name,
                                phone,
                                address_line,
                                city)
SELECT c.id,
       c.full_name,
       format('090%s', lpad((n * 2 + k)::text, 7, '0')),
       format(
               '%s %s',
               n * 3,
               (ARRAY['Nguyen Hue', 'Le Loi'])[ k]
       ),
       (ARRAY[
            'Ho Chi Minh City',
        'Ha Noi',
        'Da Nang',
        'Can Tho'
            ])[1 + ((n - 1) % 4)]
FROM generate_series(1, 84) AS cs(n)
    CROSS JOIN generate_series(1, 2) AS ads(k)
    JOIN customers c
ON c.email = format(
    'customer.%s@example.test',
    lpad(n::text, 4, '0')
    )
WHERE NOT EXISTS (
    SELECT 1 FROM customer_addresses a
    WHERE a.customer_id = c.id
      AND a.address_line = format('%s %s', n * 3, (ARRAY['Nguyen Hue', 'Le Loi'])[k])
)
ON CONFLICT DO NOTHING;


-- =========================================================
-- 8. WAREHOUSES
-- =========================================================

INSERT INTO warehouses (code, name, status)
SELECT format('DEMO-%s', lpad(n::text, 3, '0')),
       format('Demo warehouse %s', lpad(n::text, 3, '0')),
       CASE
           WHEN n % 8 = 0 THEN 'inactive'
           ELSE 'active'
           END
FROM generate_series(1, 24) AS series(n) ON CONFLICT DO NOTHING;


-- =========================================================
-- 9. INVENTORY BALANCES + OPENING MOVEMENTS
--
-- Assumptions:
--   - inventory_balances has UNIQUE (warehouse_id, product_id)
--   - inventory_movements.idempotency_key is UNIQUE
--   - both inserts execute in the same transaction
--
-- Movements are created only for balances newly inserted
-- by this seed. Existing balances are never reset to 500.
-- =========================================================

WITH inserted_balances AS (
INSERT
INTO inventory_balances (warehouse_id,
                         product_id,
                         quantity)
SELECT w.id,
       p.id,
       500
FROM generate_series(1, 24) AS ws(n)
         JOIN warehouses w
              ON w.code = format('DEMO-%s', lpad(ws.n::text, 3, '0'))
         CROSS JOIN generate_series(1, 180) AS ps(n)
         JOIN products p
              ON p.sku = format('DEMO-%s', lpad(ps.n::text, 4, '0')) ON CONFLICT DO NOTHING
    RETURNING warehouse_id, product_id
)
INSERT
INTO inventory_movements (warehouse_id,
                          product_id,
                          kind,
                          delta,
                          idempotency_key)
SELECT warehouse_id,
       product_id,
       'adjustment',
       500,
       format(
               'demo-opening-stock-%s-%s',
               warehouse_id,
               product_id
       )
FROM inserted_balances ON CONFLICT DO NOTHING;


-- =========================================================
-- 10. DEMO ORDER OWNERSHIP METADATA
-- Order seeding will use this table when implemented.
-- =========================================================

CREATE TABLE IF NOT EXISTS demo_seed_orders (
                                                seed_key
                                                TEXT
                                                PRIMARY
                                                KEY,
                                                order_id
                                                BIGINT
                                                NOT
                                                NULL
                                                UNIQUE
                                                REFERENCES
                                                orders
(
                                                id
) ON DELETE CASCADE
);
