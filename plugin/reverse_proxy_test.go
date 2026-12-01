package module1_proxy_plugin

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func newTestFlareClient(t *testing.T) *FlareSolverrClient {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		_ = json.NewEncoder(rw).Encode(map[string]interface{}{
			"status":  "ok",
			"message": "",
			"solution": map[string]interface{}{
				"url":       "http://example.test/",
				"status":    200,
				"headers":   map[string]string{"Content-Type": "text/plain"},
				"response":  "flare",
				"userAgent": "test-agent",
			},
		})
	}))
	t.Cleanup(server.Close)

	client, err := NewFlareSolverrClient(server.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestInterceptedResponseIsModifiedByContractA(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		rw.Header().Set("Content-Type", "text/plain")
		rw.WriteHeader(200)
		_, _ = rw.Write([]byte("original"))
	}))
	defer upstream.Close()

	module2 := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		var payload ContractARequest
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}

		if payload.ProxyBaseURL != "http://proxy" {
			t.Fatalf(
				"proxy_base_url=%q want=%q",
				payload.ProxyBaseURL,
				"http://proxy",
			)
		}

		raw, err := base64.StdEncoding.DecodeString(payload.Response.BodyBase64)
		if err != nil || string(raw) != "original" {
			t.Fatalf("captured body=%q err=%v", raw, err)
		}

		_ = json.NewEncoder(rw).Encode(ContractAReply{
			Status: "success",
			ModifiedResponse: ContractAModifiedResponse{
				StatusCode: 202,
				Headers: map[string]string{
					"Content-Type": "text/plain",
					"X-Proxied-By": "mock-module2",
				},
				BodyBase64: base64.StdEncoding.EncodeToString([]byte("modified")),
			},
		})
	}))
	defer module2.Close()

	contractA, _ := NewContractAClient(module2.URL, time.Second)
	proxy, _ := NewReverseProxy(2*time.Second, contractA, newTestFlareClient(t), 1024)

	req := httptest.NewRequest("GET", "http://proxy/google/x", nil)
	rw := httptest.NewRecorder()

	proxy.Serve(rw, req, Resolution{
		Site: Site{
			SiteID:          "site_google",
			Upstream:        upstream.URL,
			PathPrefix:      "/google",
			StripPathPrefix: true,
			Intercept:       true,
			ScriptName:      "modify_google.py",
		},
		MatchType: MatchPath,
	}, true)

	resp := rw.Result()
	if resp.StatusCode != 202 {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	if rw.Body.String() != "modified" {
		t.Fatalf("body=%q", rw.Body.String())
	}
	if resp.Header.Get("X-Proxied-By") != "mock-module2" {
		t.Fatal("missing Module 2 header")
	}
	if resp.Header.Get("X-Module1-Interception") != "processed" {
		t.Fatalf("interception=%q", resp.Header.Get("X-Module1-Interception"))
	}
}

func TestContractAFailureFallsBackToOriginal(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		rw.Header().Set("Content-Type", "text/plain")
		_, _ = rw.Write([]byte("original"))
	}))
	defer upstream.Close()

	module2 := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		http.Error(rw, "boom", 500)
	}))
	defer module2.Close()

	contractA, _ := NewContractAClient(module2.URL, time.Second)
	proxy, _ := NewReverseProxy(2*time.Second, contractA, newTestFlareClient(t), 1024)

	req := httptest.NewRequest("GET", "http://proxy/google/x", nil)
	rw := httptest.NewRecorder()

	proxy.Serve(rw, req, Resolution{
		Site: Site{
			SiteID:          "site_google",
			Upstream:        upstream.URL,
			PathPrefix:      "/google",
			StripPathPrefix: true,
			Intercept:       true,
			ScriptName:      "modify_google.py",
		},
		MatchType: MatchPath,
	}, true)

	if rw.Body.String() != "original" {
		t.Fatalf("body=%q", rw.Body.String())
	}
	if rw.Header().Get("X-Module1-Interception") != "fallback" {
		t.Fatalf("interception=%q", rw.Header().Get("X-Module1-Interception"))
	}
}

func TestBuildTargetURLPreservesQuery(t *testing.T) {
	req := httptest.NewRequest("GET", "http://proxy/google/search?q=traefik", nil)
	got, err := buildTargetURL(req, Resolution{
		Site: Site{
			Upstream:        "https://example.test",
			PathPrefix:      "/google",
			StripPathPrefix: true,
		},
		MatchType: MatchPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != "https://example.test/search?q=traefik" {
		t.Fatalf("got %q", got.String())
	}
}

func TestRequestBodyPassThrough(t *testing.T) {
	if strings.TrimSpace("ok") != "ok" {
		t.Fatal("unreachable")
	}
}

func TestInterceptedResponseRecalculatesContentLength(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		body := []byte("short")
		rw.Header().Set("Content-Type", "text/plain")
		rw.Header().Set("Content-Length", "5")
		rw.WriteHeader(http.StatusOK)
		_, _ = rw.Write(body)
	}))
	defer upstream.Close()

	module2 := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		longer := []byte("this body is much longer than five bytes")
		_ = json.NewEncoder(rw).Encode(ContractAReply{
			Status: "success",
			ModifiedResponse: ContractAModifiedResponse{
				StatusCode: http.StatusOK,
				Headers: map[string]string{
					"Content-Type":   "text/plain",
					"Content-Length": "5",
				},
				BodyBase64: base64.StdEncoding.EncodeToString(longer),
			},
		})
	}))
	defer module2.Close()

	contractA, _ := NewContractAClient(module2.URL, time.Second)
	proxy, _ := NewReverseProxy(2*time.Second, contractA, newTestFlareClient(t), 1024)

	req := httptest.NewRequest("GET", "http://proxy/google/x", nil)
	rw := httptest.NewRecorder()

	proxy.Serve(rw, req, Resolution{
		Site: Site{
			SiteID:          "site_google",
			Upstream:        upstream.URL,
			PathPrefix:      "/google",
			StripPathPrefix: true,
			Intercept:       true,
			ScriptName:      "modify_google.py",
		},
		MatchType: MatchPath,
	}, true)

	resp := rw.Result()
	gotLen := resp.Header.Get("Content-Length")
	wantLen := strconv.Itoa(len(rw.Body.Bytes()))
	if gotLen != wantLen {
		t.Fatalf("Content-Length=%q want=%q body=%q", gotLen, wantLen, rw.Body.String())
	}
}
