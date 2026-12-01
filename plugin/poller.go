package module1_proxy_plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

type ConfigPoller struct {
	url      string
	interval time.Duration
	client   *http.Client
	cache    *ConfigCache
	debug    bool
}

func NewConfigPoller(
	url string,
	interval time.Duration,
	timeout time.Duration,
	cache *ConfigCache,
	debug bool,
) (*ConfigPoller, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		return nil, fmt.Errorf("module1: configURL must not be empty")
	}
	if interval <= 0 || timeout <= 0 {
		return nil, fmt.Errorf("module1: poll interval and timeout must be positive")
	}
	if cache == nil {
		return nil, fmt.Errorf("module1: config cache must not be nil")
	}

	return &ConfigPoller{
		url:      url,
		interval: interval,
		client:   &http.Client{Timeout: timeout},
		cache:    cache,
		debug:    debug,
	}, nil
}

func (p *ConfigPoller) PollOnce(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return fmt.Errorf("module1: build Module 3 request: %w", err)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("module1: Module 3 request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("module1: Module 3 returned HTTP %d: %s",
			resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var doc SitesDocument
	dec := json.NewDecoder(io.LimitReader(resp.Body, 2<<20))
	if err := dec.Decode(&doc); err != nil {
		return fmt.Errorf("module1: decode Module 3 config: %w", err)
	}
	if strings.TrimSpace(doc.Version) == "" || len(doc.Sites) == 0 {
		return fmt.Errorf("module1: invalid Module 3 config document")
	}

	if err := p.cache.Replace(doc.Version, doc.Sites); err != nil {
		return fmt.Errorf("module1: reject Module 3 config: %w", err)
	}

	if p.debug {
		log.Printf("[module1] config synchronized: version=%s sites=%d", doc.Version, len(doc.Sites))
	}
	return nil
}

func (p *ConfigPoller) Run(ctx context.Context) {
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := p.PollOnce(ctx); err != nil {
				log.Printf("[module1] config poll failed; keeping last valid config: %v", err)
			}
		}
	}
}
