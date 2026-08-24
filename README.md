# causaltrace — 分布式日志因果跨度拼接服务

从分散服务日志中还原一次请求的因果跨度，校正时钟偏差、去重并拼接跨服务因果图，检测重试环与缺失边，并冻结不可变诊断快照。

## 业务闭环
1. 接收日志片段（去重、校验 trace/span 格式）
2. 声明/估算跨服务时钟偏差，校正时间戳
3. 拼接父子跨度与消息传递因果边（去重幂等）
4. 诊断：重试环检测、缺失边分类（采样丢失 vs 业务未发送）、重复投递识别
5. 工程师裁决边、确认批次、发布诊断快照（封存不可改写）

## 状态机
- 追踪批次：receiving → stitching → reviewing → confirmed → sealed
- 日志片段：pending → valid / duplicate / orphan
- 因果边：candidate → confirmed / conflict / missing
- 诊断快照：draft → published / superseded

## 持久化
SQLite（modernc.org/sqlite，纯 Go，CGO 无关）。重启后恢复未完成拼接；消息键与片段哈希保证幂等，封存快照不被后到日志改写。

## 标准命令
```bash
CGO_ENABLED=0 GOTOOLCHAIN=local go build ./cmd/causaltrace
./causaltrace --addr :8080 --db causaltrace.db
./causaltrace --smoke-test
CGO_ENABLED=0 GOTOOLCHAIN=local go vet ./...
CGO_ENABLED=0 GOTOOLCHAIN=local go test ./...
```
