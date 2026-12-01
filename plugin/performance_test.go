package module1_proxy_plugin

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func newPerfFlareClient(t *testing.T) *FlareSolverrClient {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		_ = json.NewEncoder(rw).Encode(map[string]interface{}{
			"status": "ok",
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

func TestLargeInterceptResponseSkipsContractA(t *testing.T) {
	const limit = int64(1024)
	const bodySize = 4096

	upstream := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		rw.Header().Set("Content-Type", "application/octet-stream")
		rw.Header().Set("Content-Length", strconv.Itoa(bodySize))
		_, _ = rw.Write(bytes.Repeat([]byte("A"), bodySize))
	}))
	defer upstream.Close()

	module2Calls := 0
	module2 := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		module2Calls++
		http.Error(rw, "should not be called", http.StatusInternalServerError)
	}))
	defer module2.Close()

	contractA, err := NewContractAClient(module2.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	proxy, err := NewReverseProxy(2*time.Second, contractA, newPerfFlareClient(t), limit)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("GET", "http://proxy/google/large", nil)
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
	defer resp.Body.Close()

	got, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != bodySize {
		t.Fatalf("body size=%d want=%d", len(got), bodySize)
	}
	if module2Calls != 0 {
		t.Fatalf("Contract A calls=%d want=0", module2Calls)
	}
	if resp.Header.Get("X-Module1-Interception") != "skipped-size-limit" {
		t.Fatalf("interception=%q", resp.Header.Get("X-Module1-Interception"))
	}
}

func TestCopyStreamCopiesAllBytes(t *testing.T) {
	src := bytes.NewBuffer(bytes.Repeat([]byte("x"), 256*1024))
	var dst bytes.Buffer

	n, err := copyStream(&dst, src)
	if err != nil {
		t.Fatal(err)
	}
	if n != 256*1024 || dst.Len() != 256*1024 {
		t.Fatalf("n=%d len=%d", n, dst.Len())
	}
}
