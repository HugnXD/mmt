package module1_proxy_plugin

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"time"
)

type Config struct {
	Debug                           bool     `json:"debug,omitempty"`
	AllowUnmatched                  bool     `json:"allowUnmatched,omitempty"`
	ConfigURL                       string   `json:"configURL,omitempty"`
	PollIntervalSeconds             int      `json:"pollIntervalSeconds,omitempty"`
	ConfigRequestTimeoutMillis      int      `json:"configRequestTimeoutMillis,omitempty"`
	UpstreamRequestTimeoutMillis    int      `json:"upstreamRequestTimeoutMillis,omitempty"`
	ContractAURL                    string   `json:"contractAURL,omitempty"`
	ContractATimeoutMillis          int      `json:"contractATimeoutMillis,omitempty"`
	MaxInterceptBodyBytes           int64    `json:"maxInterceptBodyBytes,omitempty"`
	AssetRequestTimeoutMillis       int      `json:"assetRequestTimeoutMillis,omitempty"`
	AssetMaxResponseBytes           int64    `json:"assetMaxResponseBytes,omitempty"`
	AssetAllowedHosts               []string `json:"assetAllowedHosts,omitempty"`
	FlareSolverrURL                 string   `json:"flareSolverrURL,omitempty"`
	FlareSolverrClientTimeoutMillis int      `json:"flareSolverrClientTimeoutMillis,omitempty"`
}

func CreateConfig() *Config {
	return &Config{
		Debug:                           false,
		AllowUnmatched:                  false,
		ConfigURL:                       "http://m1_mock_module3:8080/api/sites",
		PollIntervalSeconds:             5,
		ConfigRequestTimeoutMillis:      1500,
		UpstreamRequestTimeoutMillis:    10000,
		ContractAURL:                    "http://m1_mock_module2:8080/contract-a/process",
		ContractATimeoutMillis:          10000,
		MaxInterceptBodyBytes:           1048576,
		AssetRequestTimeoutMillis:       10000,
		AssetMaxResponseBytes:           10485760,
		AssetAllowedHosts:               []string{"m1_mock_cdn"},
		FlareSolverrURL:                 "http://m1_mock_flaresolverr:8080/v1",
		FlareSolverrClientTimeoutMillis: 10000,
	}
}

type Module1Proxy struct {
	next           http.Handler
	name           string
	debug          bool
	allowUnmatched bool
	cache          *ConfigCache
	proxy          *ReverseProxy
	assetProxy     *AssetProxy
}

func New(ctx context.Context, next http.Handler, config *Config, name string) (http.Handler, error) {
	cache := &ConfigCache{}

	poller, err := NewConfigPoller(
		config.ConfigURL,
		time.Duration(config.PollIntervalSeconds)*time.Second,
		time.Duration(config.ConfigRequestTimeoutMillis)*time.Millisecond,
		cache,
		config.Debug,
	)
	if err != nil {
		return nil, err
	}

	contractA, err := NewContractAClient(
		config.ContractAURL,
		time.Duration(config.ContractATimeoutMillis)*time.Millisecond,
	)
	if err != nil {
		return nil, err
	}

	flareSolverr, err := NewFlareSolverrClient(
		config.FlareSolverrURL,
		time.Duration(config.FlareSolverrClientTimeoutMillis)*time.Millisecond,
	)
	if err != nil {
		return nil, err
	}

	proxy, err := NewReverseProxy(
		time.Duration(config.UpstreamRequestTimeoutMillis)*time.Millisecond,
		contractA,
		flareSolverr,
		config.MaxInterceptBodyBytes,
	)
	if err != nil {
		return nil, err
	}

	assetProxy, err := NewAssetProxy(
		time.Duration(config.AssetRequestTimeoutMillis)*time.Millisecond,
		config.AssetMaxResponseBytes,
		config.AssetAllowedHosts,
	)
	if err != nil {
		return nil, err
	}

	if err := poller.PollOnce(ctx); err != nil {
		log.Printf("[module1] initial config sync failed; waiting for next poll: %v", err)
	}
	go poller.Run(ctx)

	return &Module1Proxy{
		next:           next,
		name:           name,
		debug:          config.Debug,
		allowUnmatched: config.AllowUnmatched,
		cache:          cache,
		proxy:          proxy,
		assetProxy:     assetProxy,
	}, nil
}

func (m *Module1Proxy) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
	if req.URL.Path == "/__proxy_asset" {
		m.assetProxy.Serve(rw, req, m.cache)
		return
	}

	version, loadedAt, ready := m.cache.Metadata()
	if !ready {
		rw.Header().Set("Retry-After", strconv.Itoa(1))
		http.Error(rw, "module1: configuration is not ready", http.StatusServiceUnavailable)
		return
	}

	resolution, matched, _ := m.cache.Resolve(req)
	if !matched {
		if m.allowUnmatched {
			m.next.ServeHTTP(rw, req)
			return
		}
		http.Error(rw, "module1: no site matched request", http.StatusNotFound)
		return
	}

	// These are set after upstream response headers are copied inside ReverseProxy.
	_ = version
	_ = loadedAt

	m.proxy.Serve(rw, req, resolution, m.debug)
}
