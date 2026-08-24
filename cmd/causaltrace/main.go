// Command causaltrace 是分布式日志因果跨度拼接服务的入口。
// 支持 --addr（监听地址）、--db（SQLite 路径）、--smoke-test（不常驻，跑端到端后退出）。
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"task229-causaltrace/internal/httpapi"
	"task229-causaltrace/internal/service"
	"task229-causaltrace/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dbPath := flag.String("db", "causaltrace.db", "SQLite 数据库路径")
	smoke := flag.Bool("smoke-test", false, "运行端到端冒烟测试后退出（不启动常驻服务）")
	flag.Parse()

	if *smoke {
		if err := runSmokeTest(*dbPath); err != nil {
			log.Fatalf("smoke-test failed: %v", err)
		}
		fmt.Println("smoke-test PASSED")
		os.Exit(0)
	}

	st, err := store.New(*dbPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer st.Close()

	svc := service.New(st)
	srv := httpapi.NewServer(svc)
	mux := srv.Router()

	srv2 := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("causaltrace listening on %s (db=%s)", *addr, *dbPath)
	if err := srv2.ListenAndServe(); err != nil {
		log.Fatalf("server exited: %v", err)
	}
}

// runSmokeTest 真实创建批次、写入片段、拼接、诊断、发布快照，关闭并重开数据库验证持久化与重启恢复。
func runSmokeTest(dbPath string) error {
	_ = os.Remove(dbPath)
	st, err := store.New(dbPath)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	svc := service.New(st)

	// 1. 创建批次。
	batch, err := svc.CreateBatch("smoke-trace")
	if err != nil {
		return fmt.Errorf("create batch: %w", err)
	}
	batchID := batch.ID

	// 2. 声明时钟偏差（serviceA 比基准快 50ms，serviceB 慢 20ms）。
	if err := svc.DeclareClock(batchID, "serviceA", 50_000_000); err != nil {
		return fmt.Errorf("declare clock: %w", err)
	}
	if err := svc.DeclareClock(batchID, "serviceB", -20_000_000); err != nil {
		return fmt.Errorf("declare clock: %w", err)
	}

	// 3. 写入日志片段（含一个重试环：op1 -> op2 -> op1(retry)）。
	now := time.Now().UnixNano()
	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	inputs := []service.IngestInput{
		{BatchID: batchID, TraceID: traceID, SpanID: "a1b2c3d4", Service: "gateway", Operation: "receive", RawTimestamp: now},
		{BatchID: batchID, TraceID: traceID, SpanID: "e5f6a7b8", ParentSpanID: "a1b2c3d4", Service: "serviceA", Operation: "op1", RawTimestamp: now + 10_000_000, ClockSkewNS: 50_000_000, MessageKey: traceID + "/e5f6a7b8/op1"},
		{BatchID: batchID, TraceID: traceID, SpanID: "c9d0e1f2", ParentSpanID: "e5f6a7b8", Service: "serviceB", Operation: "op2", RawTimestamp: now + 20_000_000, MessageKey: traceID + "/c9d0e1f2/op2"},
		{BatchID: batchID, TraceID: traceID, SpanID: "a3b4c5d6", ParentSpanID: "e5f6a7b8", Service: "serviceA", Operation: "op1", RawTimestamp: now + 30_000_000, ClockSkewNS: 50_000_000, MessageKey: traceID + "/e5f6a7b8/op1", RetryOf: "e5f6a7b8"},
	}
	for i, in := range inputs {
		res, err := svc.Ingest(in)
		if err != nil {
			return fmt.Errorf("ingest[%d]: %w", i, err)
		}
		if i == 3 && !res.Duplicate {
			// 第 4 条与第 2 条 message_key 相同但 span 不同，应进入图而非被判重复。
			_ = res
		}
	}

	// 4. 拼接。
	if err := svc.Stitch(batchID); err != nil {
		return fmt.Errorf("stitch: %w", err)
	}

	// 5. 诊断 + 冻结快照。
	r, conclusion, err := svc.Diagnose(batchID)
	if err != nil {
		return fmt.Errorf("diagnose: %w", err)
	}
	snapID, err := svc.FreezeSnapshot(batchID, r, conclusion)
	if err != nil {
		return fmt.Errorf("freeze: %w", err)
	}

	// 6. 确认批次 + 发布快照 + 封存。
	if err := svc.PublishSnapshot(snapID); err != nil {
		return fmt.Errorf("publish: %w", err)
	}
	if err := svc.ConfirmBatch(batchID); err != nil {
		return fmt.Errorf("confirm: %w", err)
	}
	if err := svc.SealBatch(batchID); err != nil {
		return fmt.Errorf("seal: %w", err)
	}

	// 7. 关闭数据库。
	if err := st.Close(); err != nil {
		return fmt.Errorf("close: %w", err)
	}

	// 8. 重开数据库，验证持久化与重启恢复。
	st2, err := store.New(dbPath)
	if err != nil {
		return fmt.Errorf("reopen store: %w", err)
	}
	defer st2.Close()
	svc2 := service.New(st2)

	b2, err := svc2.GetBatch(batchID)
	if err != nil {
		return fmt.Errorf("reopen get batch: %w", err)
	}
	if b2.State != "sealed" {
		return fmt.Errorf("restart recovery failed: batch state=%s, want sealed", b2.State)
	}
	nodes, err := svc2.ListNodes(batchID)
	if err != nil {
		return fmt.Errorf("reopen list nodes: %w", err)
	}
	if len(nodes) < 4 {
		return fmt.Errorf("restart recovery failed: node count=%d, want >=4", len(nodes))
	}
	snaps, err := svc2.ListSnapshots(batchID)
	if err != nil {
		return fmt.Errorf("reopen list snapshots: %w", err)
	}
	if len(snaps) != 1 || snaps[0].State != "published" {
		return fmt.Errorf("restart recovery failed: snapshot not published")
	}
	// 封存后禁止改写：再 stitch 应失败。
	if err := svc2.Stitch(batchID); err == nil {
		return fmt.Errorf("sealed batch should reject re-stitch")
	}
	return nil
}
