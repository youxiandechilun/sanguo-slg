# Agent Instructions (`sanguo-server`)

在 `sanguo-server` 目录中进行任何 Go 游戏服务端设计、开发、重构或性能优化时，**必须严格遵守** [SERVER_GUIDELINES.md](./SERVER_GUIDELINES.md) 中的全部准则：

1. **范围限制**：仅开发游戏服务端 `cmd/gameserver` 及 `internal/` 游戏业务域；**暂不开发或修改 `cmd/adminserver`、`internal/admin`、`admin-web` 后台管理系统**。
2. **分层规范**：顶层按业务域垂直拆包（`internal/<biz>/`），包内按 `handler.go` / `service.go` / `model.go + rules.go` / `repo.go + mysql_repo.go` 职责分文件，单向依赖、消费侧定义最小接口。
3. **高扩展与极简养成计算**：常规新增走 `configs/*.json` 零代码改动；新机制/新副本/新养成走独立文件注册插槽；养成计算一律走平行累加器再一步拍平，禁止模块间网状互查。
4. **极致性能与低内存**：热路径零堆分配（禁反射、禁每帧 `make(map)`/`fmt.Sprintf`）、禁用重型 ORM（仅原生 `database/sql`）、配置只读快照零拷贝、全资产与万亿数值用 `int64`、写操作强制幂等与事务账本。
5. **分批测试与路线推进**：按 [SERVER_ROADMAP.md](./SERVER_ROADMAP.md) 分 5 大批次连续推进全后端开发；**禁止写一点测一点**，每个大模块批次全部写完后再统一执行一次 `go test -race ./...`（热路径补 `-benchmem`），通过后更新进度并立即进入下一批。
