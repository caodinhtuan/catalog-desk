-- Expand only. Cutover is an explicit audited transaction, not a side effect of migrate.
CREATE TABLE authorization_policy
(
    singleton  BOOLEAN PRIMARY KEY  DEFAULT TRUE CHECK (singleton),
    mode       TEXT        NOT NULL DEFAULT 'compatibility' CHECK (mode IN ('compatibility', 'granular')),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO authorization_policy(singleton)
VALUES (TRUE);
CREATE TABLE resource_permissions
(
    resource_key    TEXT        NOT NULL,
    action_key      TEXT        NOT NULL,
    permission_code TEXT        NOT NULL REFERENCES permissions (code) ON DELETE RESTRICT,
    legacy_code     TEXT        NOT NULL CHECK (legacy_code IN ('read', 'manage', 'profile', 'admin')),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (resource_key, action_key),
    CHECK (permission_code NOT LIKE '%*%')
);
INSERT INTO permissions(code, name, group_name)
VALUES ('catalog.products:read', 'Read products', 'catalog.products'),
       ('catalog.products:create', 'Create products', 'catalog.products'),
       ('catalog.products:update', 'Update products', 'catalog.products'),
       ('catalog.products:delete', 'Delete products', 'catalog.products'),
       ('catalog.categories:read', 'Read categories', 'catalog.categories'),
       ('catalog.categories:create', 'Create categories', 'catalog.categories'),
       ('catalog.categories:update', 'Update categories', 'catalog.categories'),
       ('catalog.categories:delete', 'Delete categories', 'catalog.categories'),
       ('catalog.brands:read', 'Read brands', 'catalog.brands'),
       ('catalog.brands:create', 'Create brands', 'catalog.brands'),
       ('catalog.brands:update', 'Update brands', 'catalog.brands'),
       ('catalog.brands:delete', 'Delete brands', 'catalog.brands'),
       ('catalog.tags:read', 'Read tags', 'catalog.tags'),
       ('catalog.tags:create', 'Create tags', 'catalog.tags'),
       ('catalog.tags:update', 'Update tags', 'catalog.tags'),
       ('catalog.tags:delete', 'Delete tags', 'catalog.tags'),
       ('catalog.customers:read', 'Read customers', 'catalog.customers'),
       ('catalog.customers:create', 'Create customers', 'catalog.customers'),
       ('catalog.customers:update', 'Update customers', 'catalog.customers'),
       ('catalog.customers:delete', 'Delete customers', 'catalog.customers'),
       ('catalog.customer_addresses:read', 'Read customer_addresses', 'catalog.customer_addresses'),
       ('catalog.customer_addresses:create', 'Create customer_addresses', 'catalog.customer_addresses'),
       ('catalog.customer_addresses:update', 'Update customer_addresses', 'catalog.customer_addresses'),
       ('catalog.customer_addresses:delete', 'Delete customer_addresses', 'catalog.customer_addresses'),
       ('catalog.warehouses:read', 'Read warehouses', 'catalog.warehouses'),
       ('catalog.warehouses:create', 'Create warehouses', 'catalog.warehouses'),
       ('catalog.warehouses:update', 'Update warehouses', 'catalog.warehouses'),
       ('catalog.warehouses:delete', 'Delete warehouses', 'catalog.warehouses'),
       ('sales.orders:read', 'Read orders', 'sales.orders'),
       ('sales.orders:create', 'Create orders', 'sales.orders'),
       ('sales.orders:update', 'Update orders', 'sales.orders'),
       ('sales.orders:confirm', 'Confirm orders', 'sales.orders'),
       ('sales.orders:cancel', 'Cancel orders', 'sales.orders'),
       ('inventory.stock:read', 'Read stock', 'inventory.stock'),
       ('inventory.stock:adjust', 'Adjust stock', 'inventory.stock'),
       ('workspace.dashboard:read', 'Read dashboard', 'workspace.dashboard'),
       ('workspace.settings:read', 'Read settings', 'workspace.settings'),
       ('workspace.settings:update', 'Update settings', 'workspace.settings'),
       ('identity.profile:read', 'Read profile', 'identity.profile'),
       ('identity.profile:update', 'Update profile', 'identity.profile'),
       ('identity.users:read', 'Read users', 'identity.users'),
       ('identity.users:create', 'Create users', 'identity.users'),
       ('identity.users:update', 'Update users', 'identity.users'),
       ('identity.users:manage_roles', 'Manage roles users', 'identity.users'),
       ('identity.users:manage_admins', 'Manage admins users', 'identity.users'),
       ('identity.roles:read', 'Read roles', 'identity.roles'),
       ('identity.roles:create', 'Create roles', 'identity.roles'),
       ('identity.roles:update', 'Update roles', 'identity.roles'),
       ('identity.roles:delete', 'Delete roles', 'identity.roles'),
       ('identity.permissions:read', 'Read permissions', 'identity.permissions'),
       ('identity.permissions:create', 'Create permissions', 'identity.permissions'),
       ('identity.permissions:update', 'Update permissions', 'identity.permissions'),
       ('identity.permissions:delete', 'Delete permissions', 'identity.permissions'),
       ('identity.rbac:manage', 'Manage rbac', 'identity.rbac') ON CONFLICT(code) DO NOTHING;
INSERT INTO resource_permissions(resource_key, action_key, permission_code, legacy_code)
VALUES ('catalog.products', 'read', 'catalog.products:read', 'read'),
       ('catalog.products', 'create', 'catalog.products:create', 'manage'),
       ('catalog.products', 'update', 'catalog.products:update', 'manage'),
       ('catalog.products', 'delete', 'catalog.products:delete', 'manage'),
       ('catalog.categories', 'read', 'catalog.categories:read', 'read'),
       ('catalog.categories', 'create', 'catalog.categories:create', 'manage'),
       ('catalog.categories', 'update', 'catalog.categories:update', 'manage'),
       ('catalog.categories', 'delete', 'catalog.categories:delete', 'manage'),
       ('catalog.brands', 'read', 'catalog.brands:read', 'read'),
       ('catalog.brands', 'create', 'catalog.brands:create', 'manage'),
       ('catalog.brands', 'update', 'catalog.brands:update', 'manage'),
       ('catalog.brands', 'delete', 'catalog.brands:delete', 'manage'),
       ('catalog.tags', 'read', 'catalog.tags:read', 'read'),
       ('catalog.tags', 'create', 'catalog.tags:create', 'manage'),
       ('catalog.tags', 'update', 'catalog.tags:update', 'manage'),
       ('catalog.tags', 'delete', 'catalog.tags:delete', 'manage'),
       ('catalog.customers', 'read', 'catalog.customers:read', 'read'),
       ('catalog.customers', 'create', 'catalog.customers:create', 'manage'),
       ('catalog.customers', 'update', 'catalog.customers:update', 'manage'),
       ('catalog.customers', 'delete', 'catalog.customers:delete', 'manage'),
       ('catalog.customer_addresses', 'read', 'catalog.customer_addresses:read', 'read'),
       ('catalog.customer_addresses', 'create', 'catalog.customer_addresses:create', 'manage'),
       ('catalog.customer_addresses', 'update', 'catalog.customer_addresses:update', 'manage'),
       ('catalog.customer_addresses', 'delete', 'catalog.customer_addresses:delete', 'manage'),
       ('catalog.warehouses', 'read', 'catalog.warehouses:read', 'read'),
       ('catalog.warehouses', 'create', 'catalog.warehouses:create', 'manage'),
       ('catalog.warehouses', 'update', 'catalog.warehouses:update', 'manage'),
       ('catalog.warehouses', 'delete', 'catalog.warehouses:delete', 'manage'),
       ('sales.orders', 'read', 'sales.orders:read', 'read'),
       ('sales.orders', 'create', 'sales.orders:create', 'manage'),
       ('sales.orders', 'update', 'sales.orders:update', 'manage'),
       ('sales.orders', 'confirm', 'sales.orders:confirm', 'manage'),
       ('sales.orders', 'cancel', 'sales.orders:cancel', 'manage'),
       ('inventory.stock', 'read', 'inventory.stock:read', 'read'),
       ('inventory.stock', 'adjust', 'inventory.stock:adjust', 'manage'),
       ('workspace.dashboard', 'read', 'workspace.dashboard:read', 'read'),
       ('workspace.settings', 'read', 'workspace.settings:read', 'admin'),
       ('workspace.settings', 'update', 'workspace.settings:update', 'admin'),
       ('identity.profile', 'read', 'identity.profile:read', 'profile'),
       ('identity.profile', 'update', 'identity.profile:update', 'profile'),
       ('identity.users', 'read', 'identity.users:read', 'admin'),
       ('identity.users', 'create', 'identity.users:create', 'admin'),
       ('identity.users', 'update', 'identity.users:update', 'admin'),
       ('identity.users', 'manage_roles', 'identity.users:manage_roles', 'admin'),
       ('identity.users', 'manage_admins', 'identity.users:manage_admins', 'admin'),
       ('identity.roles', 'read', 'identity.roles:read', 'admin'),
       ('identity.roles', 'create', 'identity.roles:create', 'admin'),
       ('identity.roles', 'update', 'identity.roles:update', 'admin'),
       ('identity.roles', 'delete', 'identity.roles:delete', 'admin'),
       ('identity.permissions', 'read', 'identity.permissions:read', 'admin'),
       ('identity.permissions', 'create', 'identity.permissions:create', 'admin'),
       ('identity.permissions', 'update', 'identity.permissions:update', 'admin'),
       ('identity.permissions', 'delete', 'identity.permissions:delete', 'admin'),
       ('identity.rbac', 'manage', 'identity.rbac:manage', 'admin');

-- Used only for effective-admin invariants; runtime uses the same binding snapshot.
CREATE FUNCTION rbac_role_allows(role_key TEXT, intent TEXT) RETURNS BOOLEAN
    LANGUAGE SQL STABLE AS $$
SELECT EXISTS (SELECT 1
               FROM resource_permissions b
                        CROSS JOIN authorization_policy p
                        JOIN role_permissions g ON g.role_code = role_key
               WHERE b.resource_key || ':' || b.action_key = intent
                 AND (g.permission_code = b.permission_code OR g.permission_code = b.resource_key || ':*'
                   OR (p.mode = 'compatibility' AND g.permission_code = b.legacy_code)));
$$;

-- Preserve accepted historical codes while extending the catalog to exact resource wildcards.
ALTER TABLE permissions DROP CONSTRAINT permissions_code_check;
ALTER TABLE permissions
    ADD CONSTRAINT permissions_code_check CHECK (
        code ~ '^[a-z][a-z0-9_.:-]{1,63}$' OR
    (char_length (code)<=64 AND code ~ '^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*:\*$')
    );
