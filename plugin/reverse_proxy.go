package module1_proxy_plugin

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ReverseProxy forwards requests and optionally intercepts responses through Contract A.
type ReverseProxy struct {
	client                *http.Client
	contractA             *ContractAClient
	flareSolverr          *FlareSolverrClient
	maxInterceptBodyBytes int64
}

func NewReverseProxy(
	upstreamTimeout time.Duration,
	contractA *ContractAClient,
	flareSolverr *FlareSolverrClient,
	maxInterceptBodyBytes int64,
) (*ReverseProxy, error) {
	if upstreamTimeout <= 0 {
		return nil, fmt.Errorf("module1: upstream request timeout must be positive")
	}
	if contractA == nil {
		return nil, fmt.Errorf("module1: Contract A client must not be nil")
	}
	if flareSolverr == nil {
		return nil, fmt.Errorf("module1: FlareSolverr client must not be nil")
	}
	if maxInterceptBodyBytes <= 0 {
		return nil, fmt.Errorf("module1: maxInterceptBodyBytes must be positive")
	}

	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   20,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ForceAttemptHTTP2:     true,
	}

	return &ReverseProxy{
		client: &http.Client{
			Timeout:   upstreamTimeout,
			Transport: transport,
		},
		contractA:             contractA,
		flareSolverr:          flareSolverr,
		maxInterceptBodyBytes: maxInterceptBodyBytes,
	}, nil
}

func (p *ReverseProxy) Serve(
	rw http.ResponseWriter,
	req *http.Request,
	resolution Resolution,
	debug bool,
) {
	target, err := buildTargetURL(req, resolution)
	if err != nil {
		http.Error(rw, "module1: invalid upstream configuration", http.StatusBadGateway)
		return
	}

	outReq, err := http.NewRequestWithContext(req.Context(), req.Method, target.String(), req.Body)
	if err != nil {
		http.Error(rw, "module1: cannot create upstream request", http.StatusBadGateway)
		return
	}

	outReq.Header = cloneHeader(req.Header)
	removeHopByHopHeaders(outReq.Header)
	outReq.ContentLength = req.ContentLength
	outReq.Host = target.Host
	outReq.Header.Set("X-Module1-Site-ID", resolution.Site.SiteID)
	outReq.Header.Set("X-Module1-Original-Host", req.Host)
	outReq.Header.Set("X-Module1-Original-Path", req.URL.Path)

	var resp *http.Response
	flareState := "bypass"

	if resolution.Site.FlareSolverrEnabled && req.Method == http.MethodGet {
		solved, solveErr := p.flareSolverr.Get(
			req.Context(),
			target.String(),
			resolution.Site.FlareSolverrMaxTimeout,
		)
		if solveErr != nil {
			http.Error(rw, "module1: FlareSolverr failed: "+solveErr.Error(), http.StatusBadGateway)
			return
		}

		resp = &http.Response{
			StatusCode:    solved.StatusCode,
			Header:        solved.Headers,
			Body:          io.NopCloser(bytes.NewReader(solved.Body)),
			ContentLength: int64(len(solved.Body)),
		}
		flareState = "used"
	} else {
		var directErr error
		resp, directErr = p.client.Do(outReq)
		if directErr != nil {
			http.Error(rw, "module1: upstream request failed: "+directErr.Error(), http.StatusBadGateway)
			return
		}
	}
	defer resp.Body.Close()

	if resolution.Site.Intercept && strings.TrimSpace(resolution.Site.ScriptName) != "" {
		p.serveIntercepted(rw, req, resolution, target, resp, debug, flareState)
		return
	}

	p.writeOriginalResponse(rw, resolution, target, resp, nil, debug, "disabled", flareState)
}

func (p *ReverseProxy) serveIntercepted(
	rw http.ResponseWriter,
	req *http.Request,
	resolution Resolution,
	target *url.URL,
	resp *http.Response,
	debug bool,
	flareState string,
) {
	body, exceeded, err := readUpToLimit(resp.Body, p.maxInterceptBodyBytes)
	if err != nil {
		http.Error(rw, "module1: read upstream response failed", http.StatusBadGateway)
		return
	}

	if exceeded {
		// Too large for Contract A buffering. Preserve correctness by streaming the
		// already-read prefix plus the rest of the upstream response unchanged.
		p.writeOriginalResponse(rw, resolution, target, resp, body, debug, "skipped-size-limit", flareState)
		_, _ = copyStream(rw, resp.Body)
		return
	}

	payload := buildContractAPayload(req, target.String(), resolution, resp, body)
	processed, err := p.contractA.Process(req.Context(), payload)
	if err != nil {
		// Fail-open: Module 2 must not take the whole proxy down.
		p.writeOriginalResponse(rw, resolution, target, resp, body, debug, "fallback", flareState)
		return
	}

	copyResponseHeaders(rw.Header(), processed.Headers)
	removeHopByHopHeaders(rw.Header())

	// Module 2 may modify the response body while returning headers copied from
	// the original upstream response. Any original Content-Length is therefore
	// stale. Recalculate it from the actual modified body before writing.
	rw.Header().Set("Content-Length", strconv.Itoa(len(processed.Body)))

	setModule1ResponseHeaders(rw.Header(), resolution, target, debug, "processed", flareState)
	rw.WriteHeader(processed.StatusCode)
	_, _ = rw.Write(processed.Body)
}

func (p *ReverseProxy) writeOriginalResponse(
	rw http.ResponseWriter,
	resolution Resolution,
	target *url.URL,
	resp *http.Response,
	prefix []byte,
	debug bool,
	interceptionState string,
	flareState string,
) {
	copyResponseHeaders(rw.Header(), resp.Header)
	removeHopByHopHeaders(rw.Header())
	setModule1ResponseHeaders(rw.Header(), resolution, target, debug, interceptionState, flareState)

	rw.WriteHeader(resp.StatusCode)
	if len(prefix) > 0 {
		_, _ = rw.Write(prefix)
	}
	if interceptionState == "disabled" || interceptionState == "fallback" {
		if len(prefix) == 0 {
			_, _ = copyStream(rw, resp.Body)
		}
	}
}

func setModule1ResponseHeaders(
	header http.Header,
	resolution Resolution,
	target *url.URL,
	debug bool,
	interceptionState string,
	flareState string,
) {
	header.Set("X-Module1-Site-ID", resolution.Site.SiteID)
	header.Set("X-Module1-Match-Type", string(resolution.MatchType))
	header.Set("X-Module1-Interception", interceptionState)
	header.Set("X-Module1-FlareSolverr", flareState)
	if debug {
		header.Set("X-Module1-Upstream", resolution.Site.Upstream)
		header.Set("X-Module1-Upstream-URL", target.String())
	}
}

func readUpToLimit(reader io.Reader, limit int64) ([]byte, bool, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(data)) > limit {
		return data, true, nil
	}
	return data, false, nil
}

func buildTargetURL(req *http.Request, resolution Resolution) (*url.URL, error) {
	base, err := url.Parse(resolution.Site.Upstream)
	if err != nil {
		return nil, err
	}
	if base.Scheme != "http" && base.Scheme != "https" {
		return nil, fmt.Errorf("unsupported upstream scheme %q", base.Scheme)
	}
	if base.Host == "" {
		return nil, fmt.Errorf("upstream host is empty")
	}

	requestPath := req.URL.Path
	if resolution.MatchType == MatchPath &&
		resolution.Site.StripPathPrefix &&
		resolution.Site.PathPrefix != "" {
		requestPath = stripMatchedPrefix(requestPath, resolution.Site.PathPrefix)
	}

	base.Path = joinURLPath(base.Path, requestPath)
	base.RawPath = ""
	base.RawQuery = req.URL.RawQuery
	base.Fragment = ""
	return base, nil
}

func stripMatchedPrefix(path, prefix string) string {
	if path == prefix {
		return "/"
	}
	trimmed := strings.TrimPrefix(path, prefix)
	if trimmed == "" {
		return "/"
	}
	if !strings.HasPrefix(trimmed, "/") {
		return "/" + trimmed
	}
	return trimmed
}

func joinURLPath(basePath, requestPath string) string {
	if basePath == "" || basePath == "/" {
		if requestPath == "" {
			return "/"
		}
		if !strings.HasPrefix(requestPath, "/") {
			return "/" + requestPath
		}
		return requestPath
	}

	basePath = strings.TrimRight(basePath, "/")
	if requestPath == "" || requestPath == "/" {
		return basePath + "/"
	}
	return basePath + "/" + strings.TrimLeft(requestPath, "/")
}

func cloneHeader(src http.Header) http.Header {
	dst := make(http.Header, len(src))
	for key, values := range src {
		copied := make([]string, len(values))
		copy(copied, values)
		dst[key] = copied
	}
	return dst
}

func copyResponseHeaders(dst, src http.Header) {
	for key := range dst {
		dst.Del(key)
	}
	for key, values := range src {
		for _, value := range values {
			dst.Add(key, value)
		}
	}
}

func removeHopByHopHeaders(header http.Header) {
	for _, key := range []string{
		"Connection",
		"Proxy-Connection",
		"Keep-Alive",
		"Proxy-Authenticate",
		"Proxy-Authorization",
		"Te",
		"Trailer",
		"Transfer-Encoding",
		"Upgrade",
	} {
		header.Del(key)
	}
}
