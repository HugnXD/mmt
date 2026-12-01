package module1_proxy_plugin

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// AssetProxy implements the special /__proxy_asset endpoint.
type AssetProxy struct {
	client           *http.Client
	allowedHosts     map[string]struct{}
	maxResponseBytes int64
}

func NewAssetProxy(
	timeout time.Duration,
	maxResponseBytes int64,
	allowedHosts []string,
) (*AssetProxy, error) {
	if timeout <= 0 {
		return nil, fmt.Errorf("module1: asset request timeout must be positive")
	}
	if maxResponseBytes <= 0 {
		return nil, fmt.Errorf("module1: assetMaxResponseBytes must be positive")
	}

	allow := make(map[string]struct{}, len(allowedHosts))
	for _, host := range allowedHosts {
		host = normalizeAssetHost(host)
		if host != "" {
			allow[host] = struct{}{}
		}
	}
	if len(allow) == 0 {
		return nil, fmt.Errorf("module1: assetAllowedHosts must contain at least one host")
	}

	return &AssetProxy{
		client: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		allowedHosts:     allow,
		maxResponseBytes: maxResponseBytes,
	}, nil
}

// Serve handles /__proxy_asset?site_id=<site>&url=<absolute-url>.
func (p *AssetProxy) Serve(rw http.ResponseWriter, req *http.Request, cache *ConfigCache) {
	addAssetCORSHeaders(rw.Header())

	if req.Method == http.MethodOptions {
		rw.WriteHeader(http.StatusNoContent)
		return
	}

	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		rw.Header().Set("Allow", "GET, HEAD, OPTIONS")
		http.Error(rw, "module1: asset proxy only supports GET, HEAD, OPTIONS", http.StatusMethodNotAllowed)
		return
	}

	siteID := strings.TrimSpace(req.URL.Query().Get("site_id"))
	if siteID == "" {
		http.Error(rw, "module1: missing site_id", http.StatusBadRequest)
		return
	}

	site, found, ready := cache.SiteByID(siteID)
	if !ready {
		http.Error(rw, "module1: configuration is not ready", http.StatusServiceUnavailable)
		return
	}
	if !found || !site.Enabled {
		http.Error(rw, "module1: unknown or disabled site_id", http.StatusNotFound)
		return
	}
	if !site.AssetProxyEnabled {
		http.Error(rw, "module1: asset proxy disabled for site", http.StatusForbidden)
		return
	}

	target, err := p.validateURL(req.URL.Query().Get("url"))
	if err != nil {
		http.Error(rw, err.Error(), http.StatusBadRequest)
		return
	}

	outReq, err := http.NewRequestWithContext(req.Context(), req.Method, target.String(), nil)
	if err != nil {
		http.Error(rw, "module1: cannot create asset request", http.StatusBadRequest)
		return
	}
	copyAssetRequestHeaders(outReq.Header, req.Header)
	outReq.Host = target.Host

	resp, err := p.client.Do(outReq)
	if err != nil {
		http.Error(rw, "module1: asset fetch failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode <= 399 {
		http.Error(rw, "module1: asset redirect rejected", http.StatusBadGateway)
		return
	}

	if resp.ContentLength > p.maxResponseBytes {
		http.Error(rw, "module1: asset exceeds configured size limit", http.StatusBadGateway)
		return
	}

	copyResponseHeaders(rw.Header(), resp.Header)
	removeHopByHopHeaders(rw.Header())
	addAssetCORSHeaders(rw.Header())
	rw.Header().Set("X-Module1-Asset-Proxy", "active")
	rw.Header().Set("X-Module1-Asset-Site-ID", site.SiteID)
	rw.Header().Set("X-Module1-Asset-Source", target.Hostname())

	if resp.ContentLength >= 0 {
		rw.Header().Set("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
	}

	rw.WriteHeader(resp.StatusCode)

	if req.Method == http.MethodHead {
		return
	}

	// Known Content-Length is checked before this point. For unknown-length
	// responses, LimitReader prevents unbounded transfer.
	_, _ = copyStream(rw, io.LimitReader(resp.Body, p.maxResponseBytes))
}

func (p *AssetProxy) validateURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("module1: missing asset url")
	}

	target, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("module1: invalid asset url")
	}
	if target.Scheme != "http" && target.Scheme != "https" {
		return nil, fmt.Errorf("module1: asset url must use http or https")
	}
	if target.Host == "" {
		return nil, fmt.Errorf("module1: asset url host is required")
	}
	if target.User != nil {
		return nil, fmt.Errorf("module1: asset url userinfo is not allowed")
	}

	target.Fragment = ""

	host := normalizeAssetHost(target.Hostname())
	if _, ok := p.allowedHosts[host]; !ok {
		return nil, fmt.Errorf("module1: asset host is not allowed")
	}

	return target, nil
}

func normalizeAssetHost(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	return strings.TrimSuffix(host, ".")
}

func addAssetCORSHeaders(header http.Header) {
	header.Set("Access-Control-Allow-Origin", "*")
	header.Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
	header.Set("Access-Control-Allow-Headers", "Accept, Content-Type, Range, If-None-Match, If-Modified-Since")
	header.Set("Access-Control-Expose-Headers", "Content-Length, Content-Type, ETag, Last-Modified, Accept-Ranges")
	header.Set("Access-Control-Max-Age", "600")
}

func copyAssetRequestHeaders(dst, src http.Header) {
	for _, key := range []string{
		"Accept",
		"Accept-Encoding",
		"Range",
		"If-None-Match",
		"If-Modified-Since",
		"User-Agent",
	} {
		for _, value := range src.Values(key) {
			dst.Add(key, value)
		}
	}
}
