# 回声 · 电商评价系统

基于 Go、Kratos v3、MySQL 和 Redis 的电商评价系统。顾客发表评价，商家回复或申诉，运营负责处理待审内容。Canal 订阅并解析 MySQL binlog，通过 Kafka 将评价变更同步到 Elasticsearch。浏览器工作台内嵌在 Go 二进制中，无需安装前端工具链。

![商家按评分检索评价并回复顾客](docs/screenshots/merchant.png)

[顾客端手机视图](docs/screenshots/customer-mobile.png) · [运营审核](docs/screenshots/operator.png) · [AI 评价摘要](docs/screenshots/ai.png)

## 运行演示

准备 Go 1.26.10、Docker Compose 和 PowerShell。以下命令在新克隆的仓库根目录执行。已有本地数据库时请看下一节。

```powershell
./scripts/init-env.ps1
docker compose up -d --wait
go run ./review-service/cmd/seed
./scripts/start.ps1
```

打开 [本地工作台](http://127.0.0.1:8482/)。三个演示账号共用根目录 `.env` 中随机生成的 `DEMO_PASSWORD`。初始化脚本仅用于新环境，`seed` 在空库执行一次。重启时只需启动数据库与服务。

| 角色 | 用户名 | 演示步骤 |
| --- | --- | --- |
| 商家 | `demo_merchant` | 登录后复制店铺 ID |
| 顾客 | `demo_customer` | 输入新订单号和店铺 ID，选择评分，发表评价 |
| 运营 | `demo_reviewer` | 在待审评价里选择通过 |
| 商家 | `demo_merchant` | 查看已发布评价，回复或申诉 |
| 运营 | `demo_reviewer` | 在待审申诉里选择通过或驳回，回到顾客端查看结果 |

可用三个浏览器标签分别登录，登录状态按标签页保存。点击查询刷新列表。公开注册只允许顾客和商家。

```powershell
# 停止本机服务，保留数据库卷
./scripts/stop.ps1
docker compose stop
```

### 已有 MySQL 和 Redis

在空库导入 [review.sql](review.sql)，按 [.env.example](.env.example) 创建根目录 `.env`。将 `MYSQL_DSN` 设为 Go MySQL DSN，格式为 `用户名:密码@tcp(127.0.0.1:3306)/review_demo?charset=utf8mb4&parseTime=true`。配置随机 `JWT_SECRET`、`DEMO_PASSWORD` 和 `REDIS_ADDR`。已有数据库无需启动 Compose。仓库内的建表 SQL 仅用于新库，旧表需要单独迁移唯一索引。

只运行工作台与核心 API 时，执行 `go run ./review-service/cmd/review-service` 即可。三端启动脚本会同时运行两个 gRPC 客户端服务，日志在 `.local/`。默认只监听本机。

## 架构与接口

```mermaid
flowchart LR
  UI[浏览器工作台] -->|HTTP| R[review-service]
  B[review-b 商家] -->|gRPC| R
  O[review-o 运营] -->|gRPC| R
  R --> DB[(MySQL)]
  R --> C[本地 LRU 与 Redis]
  R -. 审核与问答 .-> AI[LangChainGo · 通义千问]
  R -. Agent 关键词检索 .-> ES
  DB -->|ROW binlog| Canal[Canal Server]
  Canal -->|FlatMessage JSON| K[Kafka]
  K --> J[review-job]
  J --> ES[(Elasticsearch)]
```

| 入口 | HTTP / gRPC | 说明 |
| --- | --- | --- |
| [review-service](review-service/openapi.yaml) | 8482 / 9492 | 账号、评价、审核、申诉、缓存统计与 AI 助手 |
| [review-b](review-b/openapi.yaml) | 8483 / 9493 | 商家回复与申诉，转发登录令牌 |
| [review-o](review-o/openapi.yaml) | 8484 / 9494 | 运营审核评价与申诉，转发登录令牌 |
| [Canal Server](compose.search.yaml) | MySQL 复制客户端 | 订阅并解析评价表的行变更，投递到 Kafka |
| [review-job](review-job/internal/job/review.go) | Kafka 消费者 | 按评价 ID 更新或删除 Elasticsearch 文档 |

工作台直接调用主服务，两个独立入口可通过联调脚本体验。除登录和注册外，业务接口使用 `Authorization: Bearer <token>`。HTTP 用 Protobuf JSON 表示消息，64 位 ID 在前端按字符串处理。

### 设计取舍

- **写入约束**　每个订单只允许一条评价，每条评价各允许一次商家回复和申诉。数据库唯一索引处理并发冲突，重复提交返回 409。订单号由演示者输入，尚未接入订单系统校验购买关系。
- **审核状态**　评价从待审核 10 进入已发布 20 或驳回 30。人工和 AI 使用同一个带状态条件的更新，只有首次审核生效。申诉通过时，事务将申诉更新为 20 并将原评价隐藏为 40。驳回申诉时，原评价保持 20。
- **访问范围**　从已签名的 JWT 提取用户、角色和店铺。顾客可以查看自己的全部评价，店铺列表仅展示已发布内容。匿名评价对其他顾客与商家隐藏作者 ID。令牌有效期为 24 小时，当前未实现主动撤销。
- **分页与缓存**　先按店铺、用户、状态、评分和关键词筛选，再稳定排序并分页。读路径依次使用本地 LRU、Redis、MySQL，使用 singleflight 合并同一页的并发加载。写入成功后切换缓存版本，旧页按 TTL 淘汰。版本号仅在单个主服务实例内有效，多实例需要共享失效通知。关键词使用 MySQL 子串匹配，适合小规模演示。

### 可选组件

- 默认直连 `127.0.0.1:9492`。可在三个模块各自的 `configs/config.yaml` 设置 `registry.consul.address` 开启注册与发现。跨容器部署时需要调整服务监听地址和健康检查可达性。
- 启用 AI 时，将根目录 `.env` 的 `ENABLE_AI` 设为 `true`，提供 `QWEN_API_KEY` 并重启。也支持既有的 `review-service/.env`。启用后评价文本、用户提问与工具查询结果会发送给模型服务，可能产生费用。模型调用失败或没有明确结论时保留待审状态。会话历史在进程内按用户和会话隔离。

## MySQL binlog → Canal → Kafka → Elasticsearch

启动 MySQL 后，从项目根目录执行以下命令。脚本启动 Kafka 3.9.1 和 Elasticsearch 8.17.3，创建主题 `reviewdb_review_info` 与[索引映射](review-job/index.json)，再启动 [Canal Server 1.1.8](https://github.com/alibaba/canal/releases/tag/canal-1.1.8) 官方容器和本机消费者 `review-job`。Canal 首次启动从当前 binlog 位置开始，演示时请先启动同步链路，再发表评价。已有索引会保留，历史评价需要单独导入空索引。

```powershell
./scripts/start-search.ps1
go test -tags=integration -run TestCanalSearch -count=1 -v ./review-job/internal/job
docker compose -f compose.search.yaml exec -T kafka /opt/kafka/bin/kafka-consumer-groups.sh --bootstrap-server kafka:9092 --group review-job --describe
```

[集成测试](review-job/internal/job/canal_integration_test.go) 只向 MySQL 写入测试数据。在 Elasticsearch 按同一个 64 位评价 ID 验证新增、正文与状态更新、中文短语和评分过滤、逻辑删除、恢复及物理删除。最后一条命令的 `LAG` 显示 Kafka 消费积压。

### 复制账号

新环境运行 `init-env.ps1` 时会生成 `.env` 和 `.local/mysql-init/02-canal.sql`。MySQL 容器首次初始化时会创建独立的 `review_canal` 账号。两个文件都含本地凭据，已排除在 Git 之外。

已有 MySQL 使用 8.4 或更新版本，开启 binlog，采用 `ROW` 和 `FULL` 行镜像。在数据库管理员会话中创建账号，替换示例中的来源地址和密码。复制权限能读取整个实例的 binlog，建议使用独立演示实例。

```sql
CREATE USER 'review_canal'@'来源地址' IDENTIFIED BY '随机密码';
GRANT SELECT ON review_demo.review_info TO 'review_canal'@'来源地址';
GRANT REPLICATION SLAVE, REPLICATION CLIENT ON *.* TO 'review_canal'@'来源地址';
```

在根目录 `.env` 填写 [.env.example](.env.example) 中的四个 `CANAL_MYSQL_*` 变量。地址从 Canal 容器访问，应与应用的 `MYSQL_DSN` 指向同一实例和库。Docker Desktop 演示环境使用 `host.docker.internal:13306`，宿主机 MySQL 监听 3306 时改为 `host.docker.internal:3306`。同一 MySQL 实例的复制客户端 ID 必须唯一，本项目在 [Compose 配置](compose.search.yaml) 中使用 18482。

### 同步与恢复

1. Canal 只订阅目标库的 `review_info`，按字段白名单发送 FlatMessage JSON，排除作者 ID 和运营备注。演示主题使用单分区，索引包含待审和隐藏评价，公开检索需过滤 `status=20`。
2. [review-job](review-job/internal/job/review.go) 按 `review_id` 覆盖或删除文档，逻辑删除和物理删除都移除文档。整条消息中的所有行处理成功后才提交 Kafka offset，失败重启后可重放。
3. Canal 在 `canal-state` 卷内的 `meta.dat` 保存复制位点。只要对应 binlog 还在，重启后就能续读。停止演示使用 `./scripts/stop.ps1` 和 `docker compose -f compose.search.yaml stop`，保留容器及卷。重建空索引或源日志已过期时需另行导入存量数据。
4. 查看订阅日志可执行 `docker compose -f compose.search.yaml exec canal tail -n 30 ../logs/example/example.log`。消费者日志位于 `.local/review-job.err.log`，Kafka 与 Elasticsearch 地址见[消费者配置](review-job/configs/config.yaml)。

## LangChainGo 自动审核与检索 Agent

主服务用 LangChainGo 的 OpenAI 兼容客户端连接通义千问，默认模型为 `qwen-flash`。在根目录 `.env` 设置 `ENABLE_AI=true` 和 `QWEN_API_KEY`，重启主服务。已启动上面的搜索链路时，可同时设置 `REVIEW_SEARCH_URL=http://127.0.0.1:9200/review`。

**自动审核**　新评价入库后立即返回待审状态。[审核客户端](review-service/internal/client/ai/ai.go) 用独立系统消息和用户消息区分审核规则与原文，使用 JSON 模式获取结论和原因。通过或有原因的驳回会写入审核人 `AI`、状态与原因。模型选择人工复核、返回无效结果或 25 秒超时时，评价保留在人工队列。后台任务在进程内执行，服务重启时未完成的任务需人工处理。

**检索 Agent**　工作台一次请求 `POST /ai/v1/agent/process`。服务端用 `llms.WithTools` 按角色提供只读工具，执行模型选择的检索，将工具结果按调用 ID 回传模型生成摘要。返回的 `finalAnswer` 是最终回答，`toolCall` 记录已执行的首个工具，`reviewIds` 列出检索到的评价编号。也可通过 `/ai/v1/agent/call_tool` 显式指定工具。两种入口都使用当前登录用户的权限。

| 提问示例 | 工具与数据范围 |
| --- | --- |
| 我最近写过哪些评价？ | `ListMyReviews` 仅顾客本人，含未发布评价 |
| 评价 123456 的商家回复是什么？ | `GetReview` 按评价编号和当前权限查详情 |
| 店铺 123456 最近收到哪些评价？ | `ListReviewByStoreID` 顾客可查看指定店铺的已发布评价，运营可按店铺查询 |
| 本店提到包装的五星评价有哪些？ | `SearchReviews` 支持关键词、评分、状态、排序和分页，商家范围锁定为本店已发布评价 |

启用 Elasticsearch 时，非个人范围的关键词检索先获取匹配的评价 ID，再从 MySQL 取当前可见的正文和商家回复，避免索引延迟导致已隐藏评价外泄。新评价可能稍后才可搜到。个人检索和未配置索引时的查询使用现有 MySQL 与缓存。模型只接收摘要需要的字段，不发送订单号、作者 ID 和附件，已驳回评价只提供编号和状态。会话按用户和 `sessionId` 隔离，最多缓存 256 个会话，每个保留最近六轮问答。

![桌面端 AI 检索与评价摘要](docs/screenshots/ai.png)

在开启 AI 的演示环境中运行真实联调。

```powershell
python scripts/ai_smoke.py
```

脚本默认请求本机 8482 端口，可通过 `REVIEW_AI_URL` 指向单独的本地实例。每次运行会创建独立测试商家和顾客，发表两条合成评价，验证直接问答、自动发布、广告驳回、顾客摘要与商家关键词检索。测试会消耗模型额度，因此不在默认 CI 中运行。下面的人工审核测试使用关闭 AI 的实例。

## 测试与开发

```powershell
go test ./...
go vet ./...
# 三端启动且已完成 seed 后运行，需要 Python 3
python scripts/smoke.py
```

联调脚本会写入两条新的演示评价，覆盖登录、身份绑定、匿名展示、重复提交、跨店权限、商家端 gRPC 转发、运营审核和申诉的两种结果。单元测试使用模拟 HTTP 服务验证索引写入失败时不会提交 Kafka offset。

### Playwright 浏览器回归

先启动 8482 端口的人工审核实例并准备 `demo_reviewer`。以下命令在 Windows 上使用独立虚拟环境与本机 Edge，无需打开个人浏览器配置。

```powershell
python -m venv .local/playwright
./.local/playwright/Scripts/python.exe -m pip install playwright
./.local/playwright/Scripts/python.exe scripts/browser_smoke.py
```

脚本仅使用 1366 × 900 桌面视口，在独立浏览器会话中注册商家和顾客，发表两条匿名评价，验证运营审核、搜索排序、回复、申诉通过与驳回、刷新和退出。测试账号和评价保留在演示库中，截图保存在 `.local/browser/`。也可用 `--channel chrome` 指定本机 Chrome。

若另有同库的 AI 实例监听 8582，可追加 `--ai`。该步骤使用本轮新建的测试顾客请求真实模型，验证工具调用和摘要，消耗模型额度。两个服务实例需使用不同的 HTTP、gRPC 端口和雪花节点编号。

### 代码生成

协议和生成代码一并提交。修改协议时，先准备 protoc 及 Go、gRPC、Kratos HTTP、validate、errors、OpenAPI 插件，再执行 `./scripts/generate.ps1`。修改依赖注入时执行以下命令。

```powershell
wire ./review-service/cmd/review-service ./review-b/cmd/review-b ./review-o/cmd/review-o ./review-job/cmd/review-job
```
