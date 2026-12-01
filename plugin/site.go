package module1_proxy_plugin

// Site represents one proxied target known by Module 1.
type Site struct {
	SiteID                 string   `json:"site_id,omitempty"`
	Enabled                bool     `json:"enabled,omitempty"`
	Upstream               string   `json:"upstream,omitempty"`
	PathPrefix             string   `json:"path_prefix,omitempty"`
	StripPathPrefix        bool     `json:"strip_path_prefix,omitempty"`
	Hosts                  []string `json:"hosts,omitempty"`
	Ports                  []int    `json:"ports,omitempty"`
	ScriptName             string   `json:"script_name,omitempty"`
	Intercept              bool     `json:"intercept,omitempty"`
	AssetProxyEnabled      bool     `json:"asset_proxy_enabled,omitempty"`
	FlareSolverrEnabled    bool     `json:"flaresolverr_enabled,omitempty"`
	FlareSolverrMaxTimeout int      `json:"flaresolverr_max_timeout_ms,omitempty"`
}

// SitesDocument is the minimal Module-3 document required by Module 1.
type SitesDocument struct {
	Version string `json:"version"`
	Sites   []Site `json:"sites"`
}
