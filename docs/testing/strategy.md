> Current contract: permission-only; các mô tả scope/06C bên dưới là evidence lịch sử đã thay đổi.
> Tests hiện tại xác minh action gates, không còn owner/assigned isolation.

# Test và benchmark strategy

Chạy checks từ project root; integration tests dùng PostgreSQL test và schema cô lập, không dùng DB nghiệp vụ để thử
mutation.

```sh
make check
make build
make benchmark-authz # opt-in, không chạy cùng race/load khác
go test ./test/web -run '^$' -bench BenchmarkLogin -benchmem
go test ./test/security -run '^$' -bench 'BenchmarkPassword' -benchmem
```

make check gồm frontend tests/typecheck, go vet và Go race suite. Regression tests bao phủ role union, scoped SQL,
IDOR/FK injection, stale authorization, cutover/bindings/wildcards, concurrency, migrations và UI form responses.

- [Hướng dẫn và danh mục tests](../../test/README.md)
- [Password benchmark và cách đọc kết quả](../performance/overview.md#password)
- [Query budgets/server resource evidence](../architecture/README.md#server)
- [Performance overview](../performance/overview.md)
- [RBAC acceptance gates 06E–06G](../plans/dynamic_rbac/plan-06-dynamic-rbac.md)
- [Migration/release rehearsal](../plans/data_migration_cicd/plan-07-data-migration-cicd.md)

Query count không thay latency/load benchmark. Local cold/miss/warm, p95/CPU/RSS và post-commit denial probes đã đo
ở [06G](../performance/overview.md#authorization); staging/production rehearsal vẫn pending.

[Documentation home](../README.md)

06E automated coverage: read-all/update-own buttons, direct request denial, hidden order-item graph, landing thiếu
dashboard/profile, wildcard effective-action projection và query budget 10/100 rows. Browser/SPA/staging rehearsal vẫn
pending.

06F có integration suite test/authorization: Redis subprocess cô lập + PostgreSQL schema,
warm/cold/corrupt/timeout/expiry, multi-instance revoke/rollback/stale fill, canceled waiter/singleflight/capacity,
wildcard/provenance, HTTP và mutation recheck. Redis-server phải có trên CI để không skip suite.

## Trạng thái validation của overview — 30/10/2026

`make check build` pass trên source snapshot `cee36e3` + working tree: 9 Node frontend tests/typecheck, go vet,
Go race suite và assets/Go binary build. Nhiều Go packages trả kết quả `(cached)`; đây không phải chạy lại mọi
integration
scenario với DB/Redis hiện tại. Không chạy lại benchmark hoặc browser/SPA/load/restore rehearsal trong lượt overview.

### Tránh hiểu nhầm pass và skip

`testutil.Database` load dotenv nhưng **skip** nếu thiếu `TEST_DATABASE_URL`; cache integration suite **skip** nếu thiếu
`redis-server`. Vì vậy `go test ./...` xanh chưa chứng minh tất cả integration tests đã chạy.
Khi cần evidence mới, dùng `go test -race -count=1 ./...`, cung cấp test DB disposable và kiểm tra verbose logs/skip;
CI 07A cần dependency preflight bắt buộc. Không cho tests trỏ vào DB nghiệp vụ.

Model/index tests: `go test ./test/model -race`. Microbenchmark lookup và HTTP benchmark không bật race, không chạy
đồng thời tải khác; xem [performance](../performance/overview.md). Model hit O (1) không biến scoped SQL hoặc toàn HTTP
request thành O (1).

IP rate limiter: `go test -race -count=1 ./test/middleware` gồm Redis subprocess test shared quota/outage/recovery.
Test Redis vẫn skip khi thiếu `redis-server`; CI cần preflight dependency để không coi skip là coverage.
