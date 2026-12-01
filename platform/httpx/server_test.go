package httpx

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewServerConfiguresRequestLimits(t *testing.T) {
	handler := http.NewServeMux()
	handler.HandleFunc("GET /probe", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	server := NewServer(":8080", handler)

	if server.Addr != ":8080" {
		t.Fatalf("server address not preserved: addr=%q", server.Addr)
	}
	// The handler is wrapped for tracing; requests must still reach it.
	recorder := httptest.NewRecorder()
	server.Handler.ServeHTTP(recorder, httptest.NewRequest("GET", "/probe", nil))
	if recorder.Code != http.StatusTeapot {
		t.Fatalf("request did not reach the handler: status %d", recorder.Code)
	}
	if server.ReadHeaderTimeout != 5*time.Second {
		t.Errorf("ReadHeaderTimeout = %s, want 5s", server.ReadHeaderTimeout)
	}
	if server.ReadTimeout != 15*time.Second {
		t.Errorf("ReadTimeout = %s, want 15s", server.ReadTimeout)
	}
	if server.WriteTimeout != 30*time.Second {
		t.Errorf("WriteTimeout = %s, want 30s", server.WriteTimeout)
	}
	if server.IdleTimeout != 60*time.Second {
		t.Errorf("IdleTimeout = %s, want 60s", server.IdleTimeout)
	}
	if server.MaxHeaderBytes != 1<<20 {
		t.Errorf("MaxHeaderBytes = %d, want %d", server.MaxHeaderBytes, 1<<20)
	}
}

func TestServeGracefullyWaitsForActiveRequests(t *testing.T) {
	address := availableAddress(t)
	requestStarted := make(chan struct{})
	releaseRequest := make(chan struct{})
	server := NewServer(address, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(requestStarted)
		<-releaseRequest
		w.WriteHeader(http.StatusNoContent)
	}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	serveResult := make(chan error, 1)
	go func() {
		serveResult <- Serve(ctx, server)
	}()

	client := &http.Client{Timeout: time.Second}
	responseResult := make(chan *http.Response, 1)
	requestErr := make(chan error, 1)
	go func() {
		deadline := time.Now().Add(time.Second)
		var lastErr error
		for time.Now().Before(deadline) {
			response, err := client.Get("http://" + address)
			if err == nil {
				responseResult <- response
				return
			}
			lastErr = err
			time.Sleep(10 * time.Millisecond)
		}
		requestErr <- lastErr
	}()

	deadline := time.Now().Add(time.Second)
	started := false
	for time.Now().Before(deadline) {
		select {
		case <-requestStarted:
			started = true
		case err := <-requestErr:
			t.Fatalf("request failed before reaching handler: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
		if started {
			break
		}
	}
	if !started {
		t.Fatal("request did not reach handler")
	}

	cancel()
	select {
	case err := <-serveResult:
		t.Fatalf("server returned before active request completed: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(releaseRequest)
	var response *http.Response
	select {
	case response = <-responseResult:
	case err := <-requestErr:
		t.Fatalf("request failed while draining: %v", err)
	case <-time.After(time.Second):
		t.Fatal("request did not complete after release")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Errorf("response status = %d, want %d", response.StatusCode, http.StatusNoContent)
	}
	select {
	case err := <-serveResult:
		if err != nil {
			t.Fatalf("Serve returned an error after graceful shutdown: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("server did not stop after the active request completed")
	}
}

func availableAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(fmt.Errorf("release test address: %w", err))
	}
	return address
}
