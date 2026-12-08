package metadata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestSearchAllRetriesAFailedPage(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(`{"hits":[{"app_id":"org.example.App","name":"Example"}],"totalHits":1}`))
	}))
	defer server.Close()
	apps, total, err := FlathubClient{BaseURL: server.URL, HTTP: server.Client()}.SearchAll(context.Background())
	if err != nil || len(apps) != 1 || total != 1 {
		t.Fatalf("apps=%d total=%d err=%v", len(apps), total, err)
	}
	if calls.Load() < 2 {
		t.Fatal("did not retry")
	}
}
