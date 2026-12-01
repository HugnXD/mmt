package module1_proxy_plugin

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
)

type MatchType string

const (
	MatchPath MatchType = "path"
	MatchHost MatchType = "host"
	MatchPort MatchType = "port"
)

type Resolution struct {
	Site      Site
	MatchType MatchType
}

type SiteResolver struct {
	sites []Site
}

func NewSiteResolver(sites []Site) (*SiteResolver, error) {
	snapshot := make([]Site, 0, len(sites))
	seenIDs := make(map[string]struct{}, len(sites))

	for _, site := range sites {
		site.SiteID = strings.TrimSpace(site.SiteID)
		site.Upstream = strings.TrimSpace(site.Upstream)
		site.PathPrefix = normalizePrefix(site.PathPrefix)

		if site.SiteID == "" {
			return nil, fmt.Errorf("module1: site_id must not be empty")
		}
		if _, exists := seenIDs[site.SiteID]; exists {
			return nil, fmt.Errorf("module1: duplicate site_id %q", site.SiteID)
		}
		seenIDs[site.SiteID] = struct{}{}

		for i := range site.Hosts {
			site.Hosts[i] = normalizeHost(site.Hosts[i])
		}

		snapshot = append(snapshot, site)
	}

	return &SiteResolver{sites: snapshot}, nil
}

// SiteByID returns a site from the current resolver snapshot.
func (r *SiteResolver) SiteByID(siteID string) (Site, bool) {
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return Site{}, false
	}
	for _, site := range r.sites {
		if site.SiteID == siteID {
			return site, true
		}
	}
	return Site{}, false
}

func (r *SiteResolver) Resolve(req *http.Request) (Resolution, bool) {
	if req == nil {
		return Resolution{}, false
	}
	if site, ok := r.resolveByPath(req.URL.Path); ok {
		return Resolution{Site: site, MatchType: MatchPath}, true
	}
	if site, ok := r.resolveByHost(req.Host); ok {
		return Resolution{Site: site, MatchType: MatchHost}, true
	}
	if site, ok := r.resolveByPort(req); ok {
		return Resolution{Site: site, MatchType: MatchPort}, true
	}
	return Resolution{}, false
}

func (r *SiteResolver) resolveByPath(path string) (Site, bool) {
	var best Site
	bestLen := -1

	for _, site := range r.sites {
		if !site.Enabled || site.PathPrefix == "" {
			continue
		}
		if prefixMatches(path, site.PathPrefix) && len(site.PathPrefix) > bestLen {
			best = site
			bestLen = len(site.PathPrefix)
		}
	}
	return best, bestLen >= 0
}

func (r *SiteResolver) resolveByHost(requestHost string) (Site, bool) {
	host := normalizeHost(requestHost)
	if host == "" {
		return Site{}, false
	}

	for _, site := range r.sites {
		if !site.Enabled {
			continue
		}
		for _, candidate := range site.Hosts {
			if candidate != "" && host == candidate {
				return site, true
			}
		}
	}
	return Site{}, false
}

func (r *SiteResolver) resolveByPort(req *http.Request) (Site, bool) {
	port, ok := requestPort(req)
	if !ok {
		return Site{}, false
	}

	for _, site := range r.sites {
		if !site.Enabled {
			continue
		}
		for _, candidate := range site.Ports {
			if candidate == port {
				return site, true
			}
		}
	}
	return Site{}, false
}

func normalizePrefix(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" || prefix == "/" {
		return prefix
	}
	if !strings.HasPrefix(prefix, "/") {
		prefix = "/" + prefix
	}
	return strings.TrimRight(prefix, "/")
}

func prefixMatches(path, prefix string) bool {
	if prefix == "" {
		return false
	}
	if prefix == "/" {
		return strings.HasPrefix(path, "/")
	}
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func normalizeHost(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(value); err == nil {
		return strings.Trim(host, "[]")
	}
	return strings.Trim(value, "[]")
}

func requestPort(req *http.Request) (int, bool) {
	if _, portText, err := net.SplitHostPort(req.Host); err == nil {
		port, err := strconv.Atoi(portText)
		return port, err == nil
	}
	if forwarded := strings.TrimSpace(req.Header.Get("X-Forwarded-Port")); forwarded != "" {
		port, err := strconv.Atoi(forwarded)
		if err == nil {
			return port, true
		}
	}
	if req.TLS != nil {
		return 443, true
	}
	return 80, true
}
