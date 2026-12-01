package module1_proxy_plugin

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ContractARequest matches the Module-1 -> Module-2 payload required by the assignment.
type ContractARequest struct {
	SiteID     string                `json:"site_id"`
	ScriptName string                `json:"script_name"`
	ProxyBaseURL string                `json:"proxy_base_url,omitempty"`
	Request    ContractARequestData  `json:"request"`
	Response   ContractAResponseData `json:"response"`
}

type ContractARequestData struct {
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers"`
}

type ContractAResponseData struct {
	StatusCode int               `json:"status_code"`
	Headers    map[string]string `json:"headers"`
	BodyBase64 string            `json:"body_base64"`
}

type ContractAReply struct {
	Status           string                    `json:"status"`
	ModifiedResponse ContractAModifiedResponse `json:"modified_response"`
}

type ContractAModifiedResponse struct {
	StatusCode int               `json:"status_code"`
	Headers    map[string]string `json:"headers"`
	BodyBase64 string            `json:"body_base64"`
}

type ProcessedResponse struct {
	StatusCode int
	Headers    http.Header
	Body       []byte
}

type ContractAClient struct {
	url    string
	client *http.Client
}

func NewContractAClient(url string, timeout time.Duration) (*ContractAClient, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		return nil, fmt.Errorf("module1: contractAURL must not be empty")
	}
	if timeout <= 0 {
		return nil, fmt.Errorf("module1: Contract A timeout must be positive")
	}

	return &ContractAClient{
		url:    url,
		client: &http.Client{Timeout: timeout},
	}, nil
}

func (c *ContractAClient) Process(ctx context.Context, payload ContractARequest) (ProcessedResponse, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return ProcessedResponse{}, fmt.Errorf("module1: encode Contract A request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(raw))
	if err != nil {
		return ProcessedResponse{}, fmt.Errorf("module1: build Contract A request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return ProcessedResponse{}, fmt.Errorf("module1: Contract A request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		diag, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return ProcessedResponse{}, fmt.Errorf(
			"module1: Contract A returned HTTP %d: %s",
			resp.StatusCode,
			strings.TrimSpace(string(diag)),
		)
	}

	var reply ContractAReply
	dec := json.NewDecoder(io.LimitReader(resp.Body, 4<<20))
	if err := dec.Decode(&reply); err != nil {
		return ProcessedResponse{}, fmt.Errorf("module1: decode Contract A response: %w", err)
	}
	if reply.Status != "success" {
		return ProcessedResponse{}, fmt.Errorf("module1: Contract A status=%q", reply.Status)
	}
	if reply.ModifiedResponse.StatusCode < 100 || reply.ModifiedResponse.StatusCode > 599 {
		return ProcessedResponse{}, fmt.Errorf("module1: invalid modified status code %d",
			reply.ModifiedResponse.StatusCode)
	}

	body, err := base64.StdEncoding.DecodeString(reply.ModifiedResponse.BodyBase64)
	if err != nil {
		return ProcessedResponse{}, fmt.Errorf("module1: decode modified body_base64: %w", err)
	}

	return ProcessedResponse{
		StatusCode: reply.ModifiedResponse.StatusCode,
		Headers:    stringMapToHeader(reply.ModifiedResponse.Headers),
		Body:       body,
	}, nil
}

func buildContractAPayload(
	req *http.Request,
	targetURL string,
	resolution Resolution,
	resp *http.Response,
	body []byte,
) ContractARequest {
	return ContractARequest{
		SiteID:     resolution.Site.SiteID,
		ScriptName: resolution.Site.ScriptName,
		ProxyBaseURL: publicProxyBaseURL(req),
		Request: ContractARequestData{
			URL:     targetURL,
			Method:  req.Method,
			Headers: headerToStringMap(req.Header),
		},
		Response: ContractAResponseData{
			StatusCode: resp.StatusCode,
			Headers:    headerToStringMap(resp.Header),
			BodyBase64: base64.StdEncoding.EncodeToString(body),
		},
	}
}

func publicProxyBaseURL(req *http.Request) string {
    scheme := strings.TrimSpace(req.Header.Get("X-Forwarded-Proto"))
    if comma := strings.IndexByte(scheme, ','); comma >= 0 {
        scheme = strings.TrimSpace(scheme[:comma])
    }

    if scheme != "http" && scheme != "https" {
        if req.URL != nil && (req.URL.Scheme == "http" || req.URL.Scheme == "https") {
            scheme = req.URL.Scheme
        } else if req.TLS != nil {
            scheme = "https"
        } else {
            scheme = "http"
        }
    }

    host := strings.TrimSpace(req.Host)
    if host == "" && req.URL != nil {
        host = req.URL.Host
    }
    if host == "" {
        return ""
    }

    return scheme + "://" + host
}

func headerToStringMap(header http.Header) map[string]string {
	out := make(map[string]string, len(header))
	for key, values := range header {
		out[key] = strings.Join(values, ", ")
	}
	return out
}

func stringMapToHeader(values map[string]string) http.Header {
	header := make(http.Header, len(values))
	for key, value := range values {
		header.Set(key, value)
	}
	return header
}
