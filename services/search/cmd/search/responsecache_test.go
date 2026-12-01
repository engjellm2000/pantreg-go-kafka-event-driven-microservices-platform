package main

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestResponseCacheCoalescesAndInvalidates(t *testing.T) {
	cache := newResponseCache(time.Minute, 100)
	var calls atomic.Int32
	release := make(chan struct{})
	handler := cache.Wrap(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		<-release
		w.Header().Set("X-Next-Cursor", "abc")
		_, _ = w.Write([]byte(`{"items":[]}`))
	})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recorder := httptest.NewRecorder()
			handler(recorder, httptest.NewRequest(http.MethodGet, "/v1/search?q=mug", nil))
			if recorder.Code != 200 || recorder.Body.String() != `{"items":[]}` || recorder.Header().Get("X-Next-Cursor") != "abc" {
				t.Errorf("response = %d %q %v", recorder.Code, recorder.Body.String(), recorder.Header())
			}
		}()
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("handler calls = %d; concurrent identical requests must share one", calls.Load())
	}
	handler(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/search?q=mug", nil))
	if calls.Load() != 1 {
		t.Fatal("cached response not reused")
	}
	cache.Invalidate()
	handler(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/search?q=mug", nil))
	if calls.Load() != 2 {
		t.Fatal("invalidation did not force a refresh")
	}
}

func TestResponseCacheSkipsErrors(t *testing.T) {
	cache := newResponseCache(time.Minute, 100)
	var calls atomic.Int32
	handler := cache.Wrap(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	})
	for i := 0; i < 2; i++ {
		recorder := httptest.NewRecorder()
		handler(recorder, httptest.NewRequest(http.MethodGet, "/v1/search?q=x", nil))
		if recorder.Code != 500 {
			t.Fatalf("status = %d", recorder.Code)
		}
	}
	if calls.Load() != 2 {
		t.Fatal("error responses must not be cached")
	}
}
