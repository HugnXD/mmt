package module1_proxy_plugin

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func assetTestCache(t *testing.T, enabled bool) *ConfigCache {
	t.Helper()
	cache := &ConfigCache{}
	if err := cache.Replace("test-v1", []Site{
		{
			SiteID:            "site_google",
			Enabled:           true,
			AssetProxyEnabled: enabled,
		},
	}); err != nil {
		t.Fatal(err)
	}
	return cache
}

func TestAssetProxyFetchAndCORS(t *testing.T) {
	cdn := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		rw.Header().Set("Content-Type", "text/css")
		_, _ = rw.Write([]byte("body{}"))
	}))
	defer cdn.Close()

	u, _ := url.Parse(cdn.URL)
	proxy, err := NewAssetProxy(2*time.Second, 1024, []string{u.Hostname()})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(
		http.MethodGet,
		"/__proxy_asset?site_id=site_google&url="+url.QueryEscape(cdn.URL+"/app.css"),
		nil,
	)
	rw := httptest.NewRecorder()
	proxy.Serve(rw, req, assetTestCache(t, true))

	if rw.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rw.Code, rw.Body.String())
	}
	if rw.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("missing CORS")
	}
	if rw.Header().Get("X-Module1-Asset-Proxy") != "active" {
		t.Fatal("missing asset proxy header")
	}
	if rw.Body.String() != "body{}" {
		t.Fatalf("body=%q", rw.Body.String())
	}
}

func TestAssetProxyOptions(t *testing.T) {
	proxy, _ := NewAssetProxy(time.Second, 1024, []string{"cdn.example"})
	req := httptest.NewRequest(http.MethodOptions, "/__proxy_asset", nil)
	rw := httptest.NewRecorder()
	proxy.Serve(rw, req, assetTestCache(t, true))

	if rw.Code != http.StatusNoContent {
		t.Fatalf("status=%d", rw.Code)
	}
	if rw.Header().Get("Access-Control-Allow-Methods") == "" {
		t.Fatal("missing CORS preflight")
	}
}

func TestAssetProxyRejectsUnallowedHost(t *testing.T) {
	proxy, _ := NewAssetProxy(time.Second, 1024, []string{"allowed.example"})
	req := httptest.NewRequest(
		http.MethodGet,
		"/__proxy_asset?site_id=site_google&url="+url.QueryEscape("https://evil.example/app.js"),
		nil,
	)
	rw := httptest.NewRecorder()
	proxy.Serve(rw, req, assetTestCache(t, true))

	if rw.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%q", rw.Code, rw.Body.String())
	}
	if !strings.Contains(rw.Body.String(), "not allowed") {
		t.Fatalf("body=%q", rw.Body.String())
	}
}

func TestAssetProxyRespectsSiteFlag(t *testing.T) {
	proxy, _ := NewAssetProxy(time.Second, 1024, []string{"cdn.example"})
	req := httptest.NewRequest(
		http.MethodGet,
		"/__proxy_asset?site_id=site_google&url="+url.QueryEscape("https://cdn.example/app.css"),
		nil,
	)
	rw := httptest.NewRecorder()
	proxy.Serve(rw, req, assetTestCache(t, false))

	if rw.Code != http.StatusForbidden {
		t.Fatalf("status=%d", rw.Code)
	}
}
