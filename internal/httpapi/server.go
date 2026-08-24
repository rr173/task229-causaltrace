// Package httpapi 提供 HTTP 接口层，所有路由以 /api 开头。
// 能力覆盖：追踪批次、日志写入、跨度查询、缺边分析、边裁决、快照发布、自检。
package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"

	"task229-causaltrace/internal/service"
)

// Server HTTP 服务。
type Server struct {
	svc *service.Service
}

// NewServer 构造 HTTP 服务。
func NewServer(svc *service.Service) *Server { return &Server{svc: svc} }

// writeJSON 统一 JSON 输出。
func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError 统一错误输出。
func writeError(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

// Router 注册全部路由。
func (s *Server) Router() *http.ServeMux {
	mux := http.NewServeMux()
	// 批次
	mux.HandleFunc("/api/batches", s.handleBatches)            // GET 列表 / POST 创建
	mux.HandleFunc("/api/batches/", s.handleBatchByID)         // GET / PUT(状态) / DELETE
	mux.HandleFunc("/api/batches/{id}/stitch", s.handleStitch) // POST 拼接
	// 日志写入
	mux.HandleFunc("/api/ingest", s.handleIngest)            // POST 单条
	mux.HandleFunc("/api/ingest/batch", s.handleIngestBatch) // POST 批量
	// 跨度查询
	mux.HandleFunc("/api/spans", s.handleSpans)         // GET 按 batch 查节点
	mux.HandleFunc("/api/fragments", s.handleFragments) // GET 按 batch 查片段
	// 时钟
	mux.HandleFunc("/api/clock", s.handleClockDeclare)           // POST 声明
	mux.HandleFunc("/api/clock/estimate", s.handleClockEstimate) // POST 估算
	mux.HandleFunc("/api/clock/", s.handleClockList)             // GET 列出
	// 因果边
	mux.HandleFunc("/api/edges", s.handleEdges)                             // GET 按 batch 查边
	mux.HandleFunc("/api/edges/{id}/confirm", s.handleEdgeConfirm)          // POST 确认
	mux.HandleFunc("/api/edges/{id}/sampled-loss", s.handleEdgeSampledLoss) // POST 标记采样丢失
	// 诊断
	mux.HandleFunc("/api/diagnose", s.handleDiagnose)                // POST 诊断
	mux.HandleFunc("/api/missing-edges", s.handleMissingEdges)       // GET 缺失边
	mux.HandleFunc("/api/retry-loops", s.handleRetryLoops)           // GET 重试环
	mux.HandleFunc("/api/report", s.handleReport)                    // POST 报告
	mux.HandleFunc("/api/metrics", s.handleMetrics)                  // GET 指标
	mux.HandleFunc("/api/classify-missing", s.handleClassifyMissing) // POST 缺失边二级判定
	// 快照
	mux.HandleFunc("/api/snapshots", s.handleSnapshots)                    // GET 列表 / POST 冻结
	mux.HandleFunc("/api/snapshots/{id}/publish", s.handleSnapshotPublish) // POST 发布
	mux.HandleFunc("/api/snapshots/{id}", s.handleSnapshotByID)            // GET 单个
	// 批次推进
	mux.HandleFunc("/api/batches/{id}/confirm", s.handleBatchConfirm) // POST
	mux.HandleFunc("/api/batches/{id}/seal", s.handleBatchSeal)       // POST
	// 自检
	mux.HandleFunc("/api/health", s.handleHealth)       // GET
	mux.HandleFunc("/api/selfcheck", s.handleSelfCheck) // GET 自检
	return mux
}

func (s *Server) handleBatches(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := s.svc.ListBatches()
		if err != nil {
			writeError(w, 500, err)
			return
		}
		writeJSON(w, 200, list)
	case http.MethodPost:
		var body struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, 400, err)
			return
		}
		b, err := s.svc.CreateBatch(body.Name)
		if err != nil {
			writeError(w, 500, err)
			return
		}
		writeJSON(w, 200, b)
	default:
		writeError(w, 405, fmt.Errorf("method not allowed"))
	}
}

func (s *Server) handleBatchByID(w http.ResponseWriter, r *http.Request) {
	id := lastSeg(r.URL.Path)
	if id == "" {
		writeError(w, 400, fmt.Errorf("batch id required"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		b, err := s.svc.GetBatch(id)
		if err != nil {
			writeError(w, 404, err)
			return
		}
		writeJSON(w, 200, b)
	default:
		writeError(w, 405, fmt.Errorf("method not allowed"))
	}
}

func (s *Server) handleStitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	id := actionID(r.URL.Path, "/api/batches/", "/stitch")
	if err := s.svc.Stitch(id); err != nil {
		writeError(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "stitched", "batch_id": id})
}

func (s *Server) handleIngest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	var in service.IngestInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, 400, err)
		return
	}
	res, err := s.svc.Ingest(in)
	if err != nil {
		writeError(w, 400, err)
		return
	}
	writeJSON(w, 201, res)
}

func (s *Server) handleIngestBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	var items []service.IngestInput
	if err := json.NewDecoder(r.Body).Decode(&items); err != nil {
		writeError(w, 400, err)
		return
	}
	var results []interface{}
	var dups int
	for _, it := range items {
		res, err := s.svc.Ingest(it)
		if err != nil {
			results = append(results, map[string]string{"error": err.Error()})
			continue
		}
		if res.Duplicate {
			dups++
		}
		results = append(results, res)
	}
	writeJSON(w, 200, map[string]interface{}{"count": len(results), "duplicates": dups, "results": results})
}
