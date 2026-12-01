package module1_proxy_plugin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFlareSolverrClientRequestGet(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		var payload map[string]interface{}
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}

		if payload["cmd"] != "request.get" {
			t.Fatalf("cmd=%v", payload["cmd"])
		}
		if payload["url"] != "https://example.test/page" {
			t.Fatalf("url=%v", payload["url"])
		}

		_ = json.NewEncoder(rw).Encode(map[string]interface{}{
			"status":  "ok",
			"message": "",
			"solution": map[string]interface{}{
				"url":    "https://example.test/page",
				"status": 200,
				"headers": map[string]string{
					"Content-Type": "text/html; charset=utf-8",
					"X-Test-Flare": "yes",
				},
				"response":  "<html>solved</html>",
				"userAgent": "MockBrowser/1.0",
			},
		})
	}))
	defer server.Close()

	client, err := NewFlareSolverrClient(server.URL, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	got, err := client.Get(context.Background(), "https://example.test/page", 5000)
	if err != nil {
		t.Fatal(err)
	}

	if got.StatusCode != 200 {
		t.Fatalf("status=%d", got.StatusCode)
	}
	if string(got.Body) != "<html>solved</html>" {
		t.Fatalf("body=%q", got.Body)
	}
	if got.Headers.Get("X-Test-Flare") != "yes" {
		t.Fatal("missing solution header")
	}
}

func TestFlareSolverrClientRejectsErrorStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		_ = json.NewEncoder(rw).Encode(map[string]interface{}{
			"status":   "error",
			"message":  "challenge failed",
			"solution": map[string]interface{}{},
		})
	}))
	defer server.Close()

	client, _ := NewFlareSolverrClient(server.URL, time.Second)
	if _, err := client.Get(context.Background(), "https://example.test/", 1000); err == nil {
		t.Fatal("expected FlareSolverr error")
	}
}
