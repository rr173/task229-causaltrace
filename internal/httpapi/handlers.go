package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"task229-causaltrace/internal/model"
	"task229-causaltrace/internal/service"
)

// IngestInput 复用 service 层输入结构。
type IngestInput = service.IngestInput

// orStr 返回非空字符串，否则返回备选。
func orStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (s *Server) handleSpans(w http.ResponseWriter, r *http.Request) {
	batchID := r.URL.Query().Get("batch_id")
	if batchID == "" {
		writeError(w, 400, fmt.Errorf("batch_id required"))
		return
	}
	nodes, err := s.svc.ListNodes(batchID)
	if err != nil {
		writeError(w, 500, err)
		return
	}
	writeJSON(w, 200, nodes)
}

func (s *Server) handleFragments(w http.ResponseWriter, r *http.Request) {
	batchID := r.URL.Query().Get("batch_id")
	if batchID == "" {
		writeError(w, 400, fmt.Errorf("batch_id required"))
		return
	}
	frags, err := s.svc.ListFragments(batchID)
	if err != nil {
		writeError(w, 500, err)
		return
	}
	writeJSON(w, 200, frags)
}

func (s *Server) handleClockDeclare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	var body struct {
		BatchID string `json:"batch_id"`
		Service string `json:"service"`
		SkewNS  int64  `json:"skew_ns"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, 400, err)
		return
	}
	if err := s.svc.DeclareClock(body.BatchID, body.Service, body.SkewNS); err != nil {
		writeError(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "declared"})
}

func (s *Server) handleClockEstimate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	var body struct {
		BatchID string           `json:"batch_id"`
		Samples map[string]int64 `json:"samples"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, 400, err)
		return
	}
	if err := s.svc.EstimateClock(body.BatchID, body.Samples); err != nil {
		writeError(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "estimated"})
}

func (s *Server) handleClockList(w http.ResponseWriter, r *http.Request) {
	batchID := lastSeg(r.URL.Path)
	if batchID == "" {
		writeError(w, 400, fmt.Errorf("batch_id required"))
		return
	}
	skews, err := s.svc.ListClockSkews(batchID)
	if err != nil {
		writeError(w, 500, err)
		return
	}
	writeJSON(w, 200, skews)
}

func (s *Server) handleEdges(w http.ResponseWriter, r *http.Request) {
	batchID := r.URL.Query().Get("batch_id")
	if batchID == "" {
		writeError(w, 400, fmt.Errorf("batch_id required"))
		return
	}
	edges, err := s.svc.ListEdges(batchID)
	if err != nil {
		writeError(w, 500, err)
		return
	}
	writeJSON(w, 200, edges)
}

func (s *Server) handleEdgeConfirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	id := actionID(r.URL.Path, "/api/edges/", "/confirm")
	if err := s.svc.ConfirmEdge(id); err != nil {
		writeError(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "confirmed", "edge_id": id})
}

func (s *Server) handleEdgeSampledLoss(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	id := actionID(r.URL.Path, "/api/edges/", "/sampled-loss")
	var body struct {
		Note string `json:"note"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if err := s.svc.MarkSampledLoss(id, body.Note); err != nil {
		writeError(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "sampled_loss", "edge_id": id})
}

func (s *Server) handleDiagnose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	var body struct {
		BatchID string `json:"batch_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, 400, err)
		return
	}
	r2, conclusion, err := s.svc.Diagnose(body.BatchID)
	if err != nil {
		writeError(w, 400, err)
		return
	}
	snapID, err := s.svc.FreezeSnapshot(body.BatchID, r2, conclusion)
	if err != nil {
		writeError(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]interface{}{
		"snapshot_id": snapID,
		"conclusion":  conclusion,
		"result":      r2,
	})
}

func (s *Server) handleMissingEdges(w http.ResponseWriter, r *http.Request) {
	batchID := r.URL.Query().Get("batch_id")
	if batchID == "" {
		writeError(w, 400, fmt.Errorf("batch_id required"))
		return
	}
	r2, _, err := s.svc.Diagnose(batchID)
	if err != nil {
		writeError(w, 400, err)
		return
	}
	writeJSON(w, 200, r2.MissingEdges)
}

func (s *Server) handleRetryLoops(w http.ResponseWriter, r *http.Request) {
	batchID := r.URL.Query().Get("batch_id")
	if batchID == "" {
		writeError(w, 400, fmt.Errorf("batch_id required"))
		return
	}
	r2, _, err := s.svc.Diagnose(batchID)
	if err != nil {
		writeError(w, 400, err)
		return
	}
	writeJSON(w, 200, r2.RetryLoops)
}

func (s *Server) handleSnapshots(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		batchID := r.URL.Query().Get("batch_id")
		if batchID == "" {
			writeError(w, 400, fmt.Errorf("batch_id required"))
			return
		}
		list, err := s.svc.ListSnapshots(batchID)
		if err != nil {
			writeError(w, 500, err)
			return
		}
		writeJSON(w, 200, list)
	default:
		writeError(w, 405, fmt.Errorf("method not allowed"))
	}
}

func (s *Server) handleSnapshotByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	id := lastSeg(r.URL.Path)
	snap, err := s.svc.GetSnapshot(id)
	if err != nil {
		writeError(w, 404, err)
		return
	}
	writeJSON(w, 200, snap)
}

func (s *Server) handleSnapshotPublish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	id := actionID(r.URL.Path, "/api/snapshots/", "/publish")
	if err := s.svc.PublishSnapshot(id); err != nil {
		writeError(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "published", "snapshot_id": id})
}

func (s *Server) handleBatchConfirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	id := actionID(r.URL.Path, "/api/batches/", "/confirm")
	if err := s.svc.ConfirmBatch(id); err != nil {
		writeError(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "confirmed", "batch_id": id})
}

func (s *Server) handleBatchSeal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	id := actionID(r.URL.Path, "/api/batches/", "/seal")
	if err := s.svc.SealBatch(id); err != nil {
		writeError(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "sealed", "batch_id": id})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	var body struct {
		BatchID    string `json:"batch_id"`
		Conclusion string `json:"conclusion"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, 400, err)
		return
	}
	r2, conclusion, err := s.svc.Diagnose(body.BatchID)
	if err != nil {
		writeError(w, 400, err)
		return
	}
	md := s.svc.RenderReport(body.BatchID, r2, orStr(body.Conclusion, conclusion))
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.WriteHeader(200)
	_, _ = w.Write([]byte(md))
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	batchID := r.URL.Query().Get("batch_id")
	if batchID == "" {
		writeError(w, 400, fmt.Errorf("batch_id required"))
		return
	}
	r2, _, err := s.svc.Diagnose(batchID)
	if err != nil {
		writeError(w, 400, err)
		return
	}
	frags, _ := s.svc.ListFragments(batchID)
	nodes, _ := s.svc.ListNodes(batchID)
	edges, _ := s.svc.ListEdges(batchID)
	m := s.svc.ComputeMetrics(batchID, len(frags), len(nodes), len(edges), r2)
	writeJSON(w, 200, m)
}

func (s *Server) handleClassifyMissing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, fmt.Errorf("method not allowed"))
		return
	}
	var body struct {
		ParentSpanID string `json:"parent_span_id"`
		ChildSpanID  string `json:"child_span_id"`
		Kind         string `json:"kind"`
		Note         string `json:"note"`
		Observed     int    `json:"observed_spans"`
		Expected     int    `json:"expected_spans"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, 400, err)
		return
	}
	me := s.svc.ClassifyMissingEdge(model.MissingEdge{
		ParentSpanID: body.ParentSpanID,
		ChildSpanID:  body.ChildSpanID,
		Kind:         body.Kind,
		Note:         body.Note,
	}, body.Expected, body.Observed)
	writeJSON(w, 200, me)
}

func (s *Server) handleSelfCheck(w http.ResponseWriter, r *http.Request) {
	report := s.svc.SelfCheck()
	code := 200
	if !report.Healthy {
		code = 500
	}
	writeJSON(w, code, report)
}

// actionID 从带动作后缀的 API 路径中提取资源 ID。
func actionID(path, prefix, suffix string) string {
	if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, suffix) {
		return ""
	}
	id := strings.TrimSuffix(strings.TrimPrefix(path, prefix), suffix)
	return strings.Trim(id, "/")
}

// lastSeg 取路径最后一段（路由形如 /api/batches/{id}）。
func lastSeg(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[i+1:]
		}
	}
	return path
}
