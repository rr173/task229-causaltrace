基于 Go 实现的分布式日志因果跨度拼接后端服务，一款后端服务，在统一基准时钟上校正跨服务时钟偏差、去重日志片段并拼接父子跨度与消息传递因果边、检测重试环与缺失边，并冻结不可变诊断快照。

# BENZHI 评测说明

## 项目类型
分布式日志因果跨度拼接服务（纯后端，无前端页面）。面向可观测性工程师，从分散服务日志中还原一次请求的因果跨度，定位重复投递、丢失确认和重试环。

## 构建与运行
```bash
CGO_ENABLED=0 GOTOOLCHAIN=local go build ./cmd/causaltrace
CGO_ENABLED=0 GOTOOLCHAIN=local go test ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go vet ./...
./causaltrace --addr :8080 --db causaltrace.db        # 常驻服务
./causaltrace --smoke-test --db causaltrace.db        # 端到端冒烟（不常驻）
```

## API 一览（前缀 /api）
- `GET  /api/batches` 列表；`POST /api/batches` 创建批次
- `GET  /api/batches/{id}` 批次详情
- `POST /api/batches/{id}/stitch` 拼接因果图
- `POST /api/batches/{id}/confirm` 确认批次
- `POST /api/batches/{id}/seal` 封存批次
- `POST /api/ingest` 单条写入；`POST /api/ingest/batch` 批量写入
- `GET  /api/spans?batch_id=` 跨度节点；`GET /api/fragments?batch_id=` 日志片段
- `POST /api/clock` 声明偏差；`POST /api/clock/estimate` 估算；`GET /api/clock/{batch_id}` 列表
- `GET  /api/edges?batch_id=` 因果边
- `POST /api/edges/{id}/confirm` 确认边；`POST /api/edges/{id}/sampled-loss` 标记采样丢失
- `POST /api/diagnose` 诊断并冻结快照
- `GET  /api/missing-edges?batch_id=` 缺失边；`GET /api/retry-loops?batch_id=` 重试环
- `GET  /api/snapshots?batch_id=` 列表；`POST /api/snapshots` 冻结；`GET /api/snapshots/{id}` 详情；`POST /api/snapshots/{id}/publish` 发布
- `GET  /api/health` 健康检查；`GET /api/selfcheck` 自检

## Docker 双架构
```bash
bash build_benzhi_docker.sh causaltrace linux/amd64
bash build_benzhi_docker.sh causaltrace linux/arm64
docker run --rm causaltrace:amd64 --smoke-test
docker run --rm causaltrace:arm64 --smoke-test
```

## --smoke-test 契约
不启动 HTTP 服务；创建批次→声明时钟→写入片段（含重试环）→拼接→诊断→冻结快照→确认→发布→封存→关闭重开数据库验证持久化，全部通过退出码 0，否则非 0。评测以此为唯一判据。
