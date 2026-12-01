package module1_proxy_plugin

import (
	"net/http"
	"sync"
	"time"
)

type ConfigCache struct {
	mu       sync.RWMutex
	resolver *SiteResolver
	version  string
	loadedAt time.Time
}

func (c *ConfigCache) Replace(version string, sites []Site) error {
	resolver, err := NewSiteResolver(sites)
	if err != nil {
		return err
	}

	c.mu.Lock()
	c.resolver = resolver
	c.version = version
	c.loadedAt = time.Now()
	c.mu.Unlock()
	return nil
}

func (c *ConfigCache) Resolve(req *http.Request) (result Resolution, matched bool, ready bool) {
	c.mu.RLock()
	resolver := c.resolver
	c.mu.RUnlock()

	if resolver == nil {
		return Resolution{}, false, false
	}

	result, matched = resolver.Resolve(req)
	return result, matched, true
}

// SiteByID reads one site from the current in-memory snapshot.
func (c *ConfigCache) SiteByID(siteID string) (Site, bool, bool) {
	c.mu.RLock()
	resolver := c.resolver
	c.mu.RUnlock()

	if resolver == nil {
		return Site{}, false, false
	}

	site, ok := resolver.SiteByID(siteID)
	return site, ok, true
}

func (c *ConfigCache) Metadata() (version string, loadedAt time.Time, ready bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.resolver == nil {
		return "", time.Time{}, false
	}
	return c.version, c.loadedAt, true
}
