# 回声 · 电商评价系统

基于 Go、Kratos v3、MySQL 和 Redis 的电商评价系统。顾客发表评价，商家回复或申诉，运营负责处理待审内容。浏览器工作台内嵌在 Go 二进制中，无需安装前端工具链。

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
  R -. 可选 .-> AI[通义千问]
  DB -. 外部 Canal .-> K[Kafka]
  K --> J[review-job]
  J --> ES[(Elasticsearch)]
```

| 入口 | HTTP / gRPC | 说明 |
| --- | --- | --- |
| [review-service](review-service/openapi.yaml) | 8482 / 9492 | 账号、评价、审核、申诉、缓存统计与 AI 助手 |
| [review-b](review-b/openapi.yaml) | 8483 / 9493 | 商家回复与申诉，转发登录令牌 |
| [review-o](review-o/openapi.yaml) | 8484 / 9494 | 运营审核评价与申诉，转发登录令牌 |
| [review-job](review-job/internal/job/review.go) | Kafka 消费者 | 将 Canal 全行变更写入 Elasticsearch |

工作台直接调用主服务，两个独立入口可通过联调脚本体验。除登录和注册外，业务接口使用 `Authorization: Bearer <token>`。HTTP 用 Protobuf JSON 表示消息，64 位 ID 在前端按字符串处理。

### 设计取舍

- **写入约束**　每个订单只允许一条评价，每条评价各允许一次商家回复和申诉。数据库唯一索引处理并发冲突，重复提交返回 409。订单号由演示者输入，尚未接入订单系统校验购买关系。
- **审核状态**　评价从待审核 10 进入已发布 20 或驳回 30。人工和 AI 使用同一个带状态条件的更新，只有首次审核生效。申诉通过时，事务将申诉更新为 20 并将原评价隐藏为 40。驳回申诉时，原评价保持 20。
- **访问范围**　从已签名的 JWT 提取用户、角色和店铺。顾客可以查看自己的全部评价，店铺列表仅展示已发布内容。匿名评价对其他顾客与商家隐藏作者 ID。令牌有效期为 24 小时，当前未实现主动撤销。
- **分页与缓存**　先按店铺、用户、状态、评分和关键词筛选，再稳定排序并分页。读路径依次使用本地 LRU、Redis、MySQL，使用 singleflight 合并同一页的并发加载。写入成功后切换缓存版本，旧页按 TTL 淘汰。版本号仅在单个主服务实例内有效，多实例需要共享失效通知。关键词使用 MySQL 子串匹配，适合小规模演示。

### 可选组件

- 默认直连 `127.0.0.1:9492`。可在三个模块各自的 `configs/config.yaml` 设置 `registry.consul.address` 开启注册与发现。跨容器部署时需要调整服务监听地址和健康检查可达性。
- 启用 AI 时，将根目录 `.env` 的 `ENABLE_AI` 设为 `true`，提供 `QWEN_API_KEY` 并重启。也支持既有的 `review-service/.env`。启用后评价文本、用户提问与工具查询结果会发送给模型服务，可能产生费用。模型调用失败或没有明确结论时保留待审状态。会话历史在进程内按用户和会话隔离。
- 按 [后台配置](review-job/configs/config.yaml) 准备 Kafka、外部 Canal 和 Elasticsearch 后，执行 `go run ./review-job/cmd/review-job`。任务消费 `review_info` 的全行 INSERT、UPDATE、DELETE，按评价 ID 覆盖写入或删除，整条消息成功后提交 offset。失败时退出，重启后重放未提交消息。默认 Compose 只提供 MySQL 与 Redis，主服务查询不依赖搜索索引。

## Kafka 与 Elasticsearch 联调

从项目根目录运行。需要 Docker Compose、Go、PowerShell 和 Python 3。脚本会启动单节点 Kafka 3.9.1 与 Elasticsearch 8.17.3，创建主题及[索引映射](review-job/index.json)，再启动本机消费者。两个容器只向本机开放端口，配置仅用于开发。

```powershell
./scripts/start-search.ps1
python scripts/search_smoke.py
```

脚本把带唯一 ID 的 Canal 格式测试事件发往 `reviewdb_review_info`。它依次检查新增、更新后的中文短语与评分过滤、删除后的搜索结果，以及 `review-job` 消费组的积压量。测试只删除自己创建的文档。Kafka 和 Elasticsearch 使用实际容器。若要同步业务库，需要另外将 Canal 的 MySQL 变更流接入同一主题。

如需检查故障重放，可在测试环境停止 Elasticsearch，发送一条消息，观察 `.local/review-job.err.log` 的分区与偏移量。恢复 Elasticsearch 后再次执行启动脚本，消费者会处理未提交的消息。停止演示时执行 `./scripts/stop.ps1` 和 `docker compose -f compose.search.yaml stop`。

## 外部 AI 联调

默认模型为 `qwen-flash`，配置位于 [config.yaml](review-service/configs/config.yaml)。按上面的说明启用 AI，准备好演示商家账号后运行以下命令。

```powershell
python scripts/ai_smoke.py
```

脚本默认请求本机 8482 端口，可通过 `REVIEW_AI_URL` 指向单独的本地实例。每次运行会创建一个测试顾客并发表两条合成评价，调用模型做问答、正常内容和广告审核、工具选择及结果摘要。测试需要可用的通义千问密钥并消耗模型额度，因此不在默认 CI 中运行。运行下面的人工审核测试前，请关闭自动审核并重启主服务。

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

脚本用独立浏览器会话注册商家和顾客，发表两条匿名评价，验证运营审核、搜索排序、回复、申诉通过与驳回、刷新和手机视口退出。测试账号和评价保留在演示库中，截图保存在 `.local/browser/`。也可用 `--channel chrome` 指定本机 Chrome。

若另有同库的 AI 实例监听 8582，可追加 `--ai`。该步骤使用本轮新建的测试顾客请求真实模型，验证工具调用和摘要，消耗模型额度。两个服务实例需使用不同的 HTTP、gRPC 端口和雪花节点编号。

### 代码生成

协议和生成代码一并提交。修改协议时，先准备 protoc 及 Go、gRPC、Kratos HTTP、validate、errors、OpenAPI 插件，再执行 `./scripts/generate.ps1`。修改依赖注入时执行以下命令。

```powershell
wire ./review-service/cmd/review-service ./review-b/cmd/review-b ./review-o/cmd/review-o ./review-job/cmd/review-job
```
