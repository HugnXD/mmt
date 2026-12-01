package module1_proxy_plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// FlareSolverrClient implements the subset of the /v1 API required by Module 1.
type FlareSolverrClient struct {
	url    string
	client *http.Client
}

type flareSolverrRequest struct {
	Cmd        string `json:"cmd"`
	URL        string `json:"url"`
	MaxTimeout int    `json:"maxTimeout"`
}

type flareSolverrResponse struct {
	Status   string               `json:"status"`
	Message  string               `json:"message"`
	Solution flareSolverrSolution `json:"solution"`
}

type flareSolverrSolution struct {
	URL       string            `json:"url"`
	Status    int               `json:"status"`
	Headers   map[string]string `json:"headers"`
	Response  string            `json:"response"`
	UserAgent string            `json:"userAgent"`
}

// SolvedResponse is normalized into the shape ReverseProxy already understands.
type SolvedResponse struct {
	StatusCode int
	Headers    http.Header
	Body       []byte
	URL        string
	UserAgent  string
}

func NewFlareSolverrClient(url string, timeout time.Duration) (*FlareSolverrClient, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		return nil, fmt.Errorf("module1: flareSolverrURL must not be empty")
	}
	if timeout <= 0 {
		return nil, fmt.Errorf("module1: FlareSolverr timeout must be positive")
	}

	return &FlareSolverrClient{
		url:    url,
		client: &http.Client{Timeout: timeout},
	}, nil
}

// Get asks FlareSolverr to fetch/render a URL with request.get.
func (c *FlareSolverrClient) Get(
	ctx context.Context,
	targetURL string,
	maxTimeoutMillis int,
) (SolvedResponse, error) {
	if maxTimeoutMillis <= 0 {
		maxTimeoutMillis = 60000
	}

	payload := flareSolverrRequest{
		Cmd:        "request.get",
		URL:        targetURL,
		MaxTimeout: maxTimeoutMillis,
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return SolvedResponse{}, fmt.Errorf("module1: encode FlareSolverr request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(raw))
	if err != nil {
		return SolvedResponse{}, fmt.Errorf("module1: build FlareSolverr request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return SolvedResponse{}, fmt.Errorf("module1: FlareSolverr request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		diag, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return SolvedResponse{}, fmt.Errorf(
			"module1: FlareSolverr returned HTTP %d: %s",
			resp.StatusCode,
			strings.TrimSpace(string(diag)),
		)
	}

	var decoded flareSolverrResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&decoded); err != nil {
		return SolvedResponse{}, fmt.Errorf("module1: decode FlareSolverr response: %w", err)
	}

	if decoded.Status != "ok" {
		return SolvedResponse{}, fmt.Errorf(
			"module1: FlareSolverr status=%q message=%q",
			decoded.Status,
			decoded.Message,
		)
	}
	if decoded.Solution.Status < 100 || decoded.Solution.Status > 599 {
		return SolvedResponse{}, fmt.Errorf(
			"module1: invalid FlareSolverr solution status %d",
			decoded.Solution.Status,
		)
	}

	return SolvedResponse{
		StatusCode: decoded.Solution.Status,
		Headers:    stringMapToHeader(decoded.Solution.Headers),
		Body:       []byte(decoded.Solution.Response),
		URL:        decoded.Solution.URL,
		UserAgent:  decoded.Solution.UserAgent,
	}, nil
}
