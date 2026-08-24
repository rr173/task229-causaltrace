package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"task229-causaltrace/internal/service"
	"task229-causaltrace/internal/store"
)

func TestBug02_ConcurrentBatchCreationKeepsAllBatches(t *testing.T) {
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	ts := httptest.NewServer(NewServer(service.New(st)).Router())
	defer ts.Close()

	const workers = 20
	start := make(chan struct{})
	results := make(chan struct {
		status int
		id     string
	}, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			body, _ := json.Marshal(map[string]string{"name": "parallel-" + string(rune('a'+i))})
			resp, err := http.Post(ts.URL+"/api/batches", "application/json", bytes.NewReader(body))
			if err != nil {
				results <- struct {
					status int
					id     string
				}{status: 599}
				return
			}
			defer resp.Body.Close()
			data, _ := io.ReadAll(resp.Body)
			var batch struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(data, &batch)
			results <- struct {
				status int
				id     string
			}{status: resp.StatusCode, id: batch.ID}
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)

	ids := map[string]bool{}
	created := 0
	for result := range results {
		if result.status == http.StatusCreated {
			created++
			if result.id == "" || ids[result.id] {
				t.Fatalf("duplicate or empty created id: %+v", result)
			}
			ids[result.id] = true
		} else if result.status != http.StatusConflict {
			t.Fatalf("unexpected concurrent create status: %+v", result)
		}
	}
	if created != workers {
		t.Fatalf("all concurrent creates must be retained: created=%d want=%d", created, workers)
	}
	all, err := service.New(st).ListBatches()
	if err != nil {
		t.Fatalf("list batches: %v", err)
	}
	if len(all) != workers {
		t.Fatalf("persisted batch count=%d want=%d", len(all), workers)
	}
}
