package server_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"

	"vopinion/internal/server"
)

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	return addr
}

func waitHealthy(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get("http://" + addr + "/healthz")
		if err == nil {
			resp.Body.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("server on %s never became healthy", addr)
}

func TestRunShutsDownOnCancel(t *testing.T) {
	addr := freeAddr(t)
	afterCalled := make(chan struct{})

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- server.Run(ctx, server.Config{
			Addr:            addr,
			Handler:         mux,
			ShutdownTimeout: 2 * time.Second,
			AfterShutdown:   func() { close(afterCalled) },
		})
	}()

	waitHealthy(t, addr)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run returned %v", err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("server did not stop on context cancellation")
	}

	select {
	case <-afterCalled:
	case <-time.After(time.Second):
		t.Fatal("AfterShutdown was not called")
	}

	if _, err := net.DialTimeout("tcp", addr, 200*time.Millisecond); err == nil {
		t.Fatal("port is still accepting connections")
	}
}

func TestRunAlreadyCanceled(t *testing.T) {
	addr := freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := server.Run(ctx, server.Config{
		Addr:            addr,
		Handler:         http.NewServeMux(),
		ShutdownTimeout: 200 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
}

func TestRunDoesNotHangOnSlowRequest(t *testing.T) {
	addr := freeAddr(t)
	started := make(chan struct{})

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		close(started)
		time.Sleep(2 * time.Second)
		fmt.Fprint(w, "late")
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- server.Run(ctx, server.Config{
			Addr:            addr,
			Handler:         mux,
			ShutdownTimeout: 150 * time.Millisecond,
		})
	}()

	waitHealthy(t, addr)

	go func() {
		resp, err := http.Get("http://" + addr + "/slow")
		if err == nil {
			resp.Body.Close()
		}
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("slow handler never started")
	}

	begin := time.Now()
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run: %v", err)
		}
		if elapsed := time.Since(begin); elapsed > 1500*time.Millisecond {
			t.Fatalf("shutdown took %s, expected to respect the 150ms timeout", elapsed)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown hung on a slow request")
	}
}
