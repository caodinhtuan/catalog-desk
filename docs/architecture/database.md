# Database — tổng quan

PostgreSQL là nguồn dữ liệu chính. Entities dùng kiểu Go rõ ràng; SQL nằm ở repository,
không đọc form thành câu SQL tùy ý. Xem [cấu trúc backend](README.md#modules).

<a id="object-map"></a>

## Ownership theo table

Mapping core bên dưới; `user_roles` bổ sung quan hệ nhiều role cho user.
Các bảng authorization bindings/audit/versions và business outbox được thêm qua migrations sau.

| Table / khóa                                         | Entity                                                                                             | Repository / nơi sở hữu SQL                                                                                                                                                | HTTP / UI                                                                                                                                                                                                                                                      |
|------------------------------------------------------|----------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `categories` / `id`                                  | [model.Category](../../internal/model/category.go)                                                 | [CategoryRepository](../../internal/repository/category.go)                                                                                                                | [category_resource.go](../../internal/modules/catalog/category_resource.go), CRUD `/categories`                                                                                                                                                                |
| `brands` / `id`                                      | [model.Brand](../../internal/model/brand.go)                                                       | [BrandRepository](../../internal/repository/brand.go)                                                                                                                      | [brand_resource.go](../../internal/modules/catalog/brand_resource.go), CRUD `/brands`                                                                                                                                                                          |
| `tags` / `id`                                        | [model.Tag](../../internal/model/tag.go)                                                           | [TagRepository](../../internal/repository/tag.go)                                                                                                                          | [tag_resource.go](../../internal/modules/catalog/tag_resource.go), CRUD `/tags`                                                                                                                                                                                |
| `products` / `id`                                    | [model.Product](../../internal/model/product.go)                                                   | [ProductRepository](../../internal/repository/product.go); `ProductForShare` cho transaction                                                                               | [product_resource.go](../../internal/modules/catalog/product_resource.go), CRUD `/products`; product status trong [controller.go](../../internal/modules/orders/controller.go)                                                                                 |
| `product_tags` / (`product_id`,`tag_id`)             | [model.ProductTag](../../internal/model/product_tag.go)                                            | [product_tag.go](../../internal/repository/product_tag.go), lưu cùng product                                                                                               | Tag picker trong product form/detail, không CRUD độc lập                                                                                                                                                                                                       |
| `customers` / `id`                                   | [model.Customer](../../internal/model/customer.go)                                                 | [CustomerRepository](../../internal/repository/customer.go); `CustomerForShare`                                                                                            | [customer_resource.go](../../internal/modules/catalog/customer_resource.go), CRUD `/customers`                                                                                                                                                                 |
| `customer_addresses` / `id`                          | [model.CustomerAddress](../../internal/model/customer_address.go)                                  | [CustomerAddressRepository](../../internal/repository/customer_address.go); copy snapshot tại [CreateOrder](../../internal/modules/orders/transaction_repository.go)       | [customer_address_resource.go](../../internal/modules/catalog/customer_address_resource.go), CRUD `/customer_addresses`                                                                                                                                        |
| `warehouses` / `id`                                  | [model.Warehouse](../../internal/model/warehouse.go)                                               | [WarehouseRepository](../../internal/repository/warehouse.go); `WarehouseForShare`                                                                                         | [warehouse_resource.go](../../internal/modules/catalog/warehouse_resource.go), CRUD `/warehouses`                                                                                                                                                              |
| `orders` / `id`                                      | [model.Order](../../internal/model/order.go); `OrderDetail` là projection                          | [orders.Repository](../../internal/modules/orders/repository.go), [transaction_repository.go](../../internal/modules/orders/transaction_repository.go)                     | [controller.go](../../internal/modules/orders/controller.go), `/orders`, create/detail/items/confirm/cancel                                                                                                                                                    |
| `order_items` / (`order_id`,`product_id`)            | [model.OrderItem](../../internal/model/order_item.go); `OrderLine` thêm product status             | [item_repository.go](../../internal/modules/orders/item_repository.go), detail JOIN trong [orders/repository.go](../../internal/modules/orders/repository.go)              | Đi cùng order, không CRUD table riêng                                                                                                                                                                                                                          |
| `inventory_balances` / (`warehouse_id`,`product_id`) | [model.InventoryBalance](../../internal/model/inventory_balance.go)                                | [balance_repository.go](../../internal/modules/inventory/balance_repository.go), list JOIN trong [inventory/repository.go](../../internal/modules/inventory/repository.go) | GET/POST `/inventory`; cập nhật từ confirm/cancel order                                                                                                                                                                                                        |
| `inventory_movements` / `id`                         | [model.InventoryMovement](../../internal/model/inventory_movement.go)                              | [movement_repository.go](../../internal/modules/inventory/movement_repository.go)                                                                                          | Phát sinh từ adjust/confirm/cancel; không CRUD trực tiếp                                                                                                                                                                                                       |
| `roles` / `code`                                     | [model.Role](../../internal/model/rbac.go), thêm projection permissions/member count               | [RoleRepository](../../internal/repository/role.go)                                                                                                                        | [role_controller.go](../../internal/modules/identity/role_controller.go), role form và danh sách trong `/users`                                                                                                                                                |
| `permissions` / `code`                               | [model.Permission](../../internal/model/rbac.go), thêm số role sử dụng                             | [PermissionRepository](../../internal/repository/permission.go)                                                                                                            | [permission_controller.go](../../internal/modules/identity/permission_controller.go), CRUD `/permissions`                                                                                                                                                      |
| `role_permissions` / (`role_code`,`permission_code`) | [model.RolePermission](../../internal/model/rbac.go)                                               | [role_permission.go](../../internal/repository/role_permission.go); đọc trong roles/session và kiểm tra quyền tại `identity.Identity`/`identity.RBAC`                      | Checkbox trong role form; không CRUD riêng                                                                                                                                                                                                                     |
| `users` / `id`                                       | [model.Account](../../internal/model/user.go) đầy đủ cột; `model.User` là projection không có hash | [user.go](../../internal/repository/user.go), [account.go](../../internal/modules/identity/account.go); login/session trong identity module                                | [user_controller.go](../../internal/modules/identity/user_controller.go), [profile_controller.go](../../internal/modules/identity/profile_controller.go), login/logout; [preferences_controller.go](../../internal/modules/identity/preferences_controller.go) |
| `user_sessions` / `token_hash`                       | [model.UserSession](../../internal/model/user_session.go)                                          | [session.go](../../internal/repository/session.go); thu hồi session trong account/RBAC operations                                                                          | Cookie đăng nhập, identify middleware, logout                                                                                                                                                                                                                  |
| `login_attempts` / `key_hash`                        | [model.LoginAttempt](../../internal/model/login_attempt.go)                                        | [login_attempt.go](../../internal/repository/login_attempt.go), [login.go](../../internal/modules/identity/login.go)                                                       | `POST /login`, không CRUD admin                                                                                                                                                                                                                                |
| `workspace_settings` / `id=1`                        | [model.WorkspaceSettings](../../internal/model/workspace_settings.go)                              | [WorkspaceRepository](../../internal/repository/workspace.go)                                                                                                              | [settings.go](../../internal/web/workspace/settings.go); identify nạp settings vào request context                                                                                                                                                             |

`schema_migrations` là bảng kỹ thuật của migration runner, không có domain CRUD.
`Row`, `Option`, `Page`, `OrderDetail` và user session projection là dữ liệu phục vụ view,
không phải mỗi struct tương ứng một bảng.

## Transaction và data contracts

- Tiền VND/quantity dùng integer/int64; validate overflow và không parse số đã format làm dữ liệu chuẩn.
- Product và product_tags lưu trong cùng transaction; lỗi quan hệ rollback toàn bộ.
- Order giữ snapshot tên/SKU/giá và địa chỉ. Confirm/cancel lock order/balances,
  cập nhật stock và movements cùng transaction.
- Sửa quantity nhận 1–10.000; `SetItem` riêng cho phép 0 để xóa item.
- Inventory adjust cần delta khác 0, product/warehouse active, balance hợp lệ và idempotency key.
  Cùng key/payload giữ kết quả; cùng key khác payload bị từ chối.
- Quyền áp dụng toàn resource/action; transaction mutation đọc lại quyền hiện tại trong DB.

<a id="migrations"></a>

## Migrations và seed

Có 8 SQL migrations `0001`–`0008`, được embed vào binary.
Runner giữ advisory lock, so filename trong `schema_migrations` và chạy pending migrations
trong transaction. Chưa có automatic down hoặc content checksum.

```sh
make migrate
make seed
```

Không sửa/gộp migration đã apply hoặc sửa tracking để ép chạy lại.
`make seed` bootstrap RBAC và một admin trên DB chưa có users; không tạo dữ liệu demo.
`make seed-demo` tạo fixtures local, giữ account/password/grants đã có; `make seed-reset` refresh toàn bộ application
data ở mọi môi trường, kể cả DB đã bootstrap.
Xem [RBAC bootstrap](../rbac/design.md#seed-bootstrap).
Tests dùng `TEST_DATABASE_URL` và schema cô lập.

| Migration | Ý chính                                                                |
|-----------|------------------------------------------------------------------------|
| 0001–0003 | Core schema, resource permissions, user_roles                          |
| 0004–0006 | Lịch sử record scopes, granular bindings, authorization cache versions |
| 0007      | Bỏ record scopes/Data access, giữ business rows/grants/audit           |
| 0008      | Durable invalidation outbox cho business cache                         |

Binary rollback phải tương thích schema; binary cũ cần bảng/cột đã drop không dùng lại sau 0007.
Source SQL tại [migrations](../../migrations); outbox/restore theo [Vận hành](../operations/README.md#business-cache).

[Docs](../README.md)
