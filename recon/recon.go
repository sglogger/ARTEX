// Package recon answers passive reconnaissance questions from public sources:
// certificate transparency (crt.sh) and internet scan databases (Shodan,
// Censys) for subdomains and exposed services, without sending a packet to the
// target. It also drives an optional FlareSolverr service, which fetches pages
// behind bot-protection challenges with a real browser.
//
// Every source can be switched on/off on its own; sources that need a key or a
// service URL are skipped (and reported as skipped) until one is configured.
// Results carry a per-source status, because an empty list is only meaningful
// when every applicable source actually answered.
package recon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// Source identifiers. They double as setting keys and as the names reported in results.
const (
	SourceCrtSh        = "crtsh"
	SourceShodan       = "shodan"
	SourceCensys       = "censys"
	SourceFlareSolverr = "flaresolverr"
)

// Credential kinds of a source.
const (
	KeyNone     = "none"     // works without configuration
	KeyOptional = "optional" // a key raises limits
	KeyRequired = "required" // skipped until a key is set
	KeyURL      = "url"      // skipped until a service URL is set
)

// SourceInfo describes one source for the settings UI and the tool output.
type SourceInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Key         string `json:"key"`       // none | optional | required | url
	KeyLabel    string `json:"key_label"` // form label for the credential
	KeyHint     string `json:"key_hint"`  // placeholder / format hint
}

// Sources lists every supported source in display order.
var Sources = []SourceInfo{
	{SourceCrtSh, "crt.sh", "Certificate transparency logs: host names from every publicly logged TLS certificate of a domain. Free, no key; often slow.", "https://crt.sh", KeyNone, "", ""},
	{SourceShodan, "Shodan", "Internet scan database: open ports, banners, products and CVE tags per IP, and known subdomains per domain. Domain lookups cost query credits.", "https://account.shodan.io", KeyRequired, "API key", "Shodan API key"},
	{SourceCensys, "Censys", "Internet scan database (Censys Platform): services, software and TLS details per IP.", "https://platform.censys.io", KeyRequired, "Personal access token", "PAT, optionally followed by :organization-id"},
	{SourceFlareSolverr, "FlareSolverr", "Self-hosted browser service that solves bot-protection challenges (Cloudflare and similar) and returns the page and its cookies. Start it with the docker compose profile \"flaresolverr\".", "https://github.com/FlareSolverr/FlareSolverr", KeyURL, "Service URL", "http://flaresolverr:8191"},
}

// SourceByID returns the source description, or false for an unknown id.
func SourceByID(id string) (SourceInfo, bool) {
	for _, s := range Sources {
		if s.ID == id {
			return s, true
		}
	}
	return SourceInfo{}, false
}

// Settings is the runtime configuration, read on every call so UI changes apply immediately.
type Settings struct {
	Enabled map[string]bool   // missing entry = enabled
	Keys    map[string]string // per-source API key or service URL
	// Proxy is the egress proxy for the OSINT sources (http/https/socks5);
	// empty = direct. FlareSolverr is called directly (it is a local service).
	Proxy string
	// TargetProxy is handed to FlareSolverr for its browser, so the challenge
	// is solved from the same egress IP as the rest of the target traffic.
	TargetProxy string
}

func (s Settings) enabled(id string) bool {
	on, ok := s.Enabled[id]
	return !ok || on
}

func (s Settings) key(id string) string { return strings.TrimSpace(s.Keys[id]) }

// usable reports whether a source is switched on and has the credential it requires.
func (s Settings) usable(id string) (bool, string) {
	if !s.enabled(id) {
		return false, "disabled in settings"
	}
	info, _ := SourceByID(id)
	switch {
	case info.Key == KeyRequired && s.key(id) == "":
		return false, "no API key configured"
	case info.Key == KeyURL && s.key(id) == "":
		return false, "no service URL configured"
	}
	return true, ""
}

// Service is safe for concurrent use.
type Service struct {
	settings func() Settings
	cacheDir string
	// BaseURL overrides per source (tests only).
	BaseURL map[string]string

	mu      sync.Mutex
	clients map[string]*http.Client
	blobs   map[string]cachedBlob
	gates   map[string]*rateGate
}

// New builds a service. cacheDir mirrors lookup answers to disk, so restarts
// and outages don't lose them; empty = memory only.
func New(settings func() Settings, cacheDir string) *Service {
	s := &Service{
		settings: settings,
		cacheDir: cacheDir,
		clients:  map[string]*http.Client{},
		blobs:    map[string]cachedBlob{},
		gates:    map[string]*rateGate{},
	}
	go s.prune()
	return s
}

func (s *Service) base(source, def string) string {
	if u := s.BaseURL[source]; u != "" {
		return strings.TrimRight(u, "/")
	}
	return def
}

func (s *Service) gate(source string) *rateGate {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.gates[source]
	if g == nil {
		g = &rateGate{}
		s.gates[source] = g
	}
	return g
}

func (s *Service) client(proxy string) *http.Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.clients[proxy]; ok {
		return c
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil // never inherit HTTP(S)_PROXY: lookups must not go through the recording proxy
	if proxy != "" {
		if u, err := url.Parse(proxy); err == nil {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	c := &http.Client{Transport: tr, Timeout: 120 * time.Second}
	s.clients[proxy] = c
	return c
}

// httpError keeps the status so callers can tell "not found" from failures.
type httpError struct {
	status int
	body   string
}

func (e *httpError) Error() string {
	if e.body == "" {
		return fmt.Sprintf("HTTP %d", e.status)
	}
	return fmt.Sprintf("HTTP %d: %s", e.status, e.body)
}

func isNotFound(err error) bool {
	he, ok := err.(*httpError)
	return ok && he.status == http.StatusNotFound
}

// doJSON performs a request through the given proxy and decodes a JSON response into out.
func (s *Service) doJSON(ctx context.Context, proxy, method, rawURL string, header map[string]string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "artex-recon/1")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := s.client(proxy).Do(req)
	if err != nil {
		return redactErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return &httpError{status: resp.StatusCode, body: strings.TrimSpace(string(b))}
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// redactErr drops the query string from url errors: Shodan takes its key as a
// query parameter, and errors end up in tool output and logs.
func redactErr(err error) error {
	if ue, ok := err.(*url.Error); ok {
		if u, perr := url.Parse(ue.URL); perr == nil {
			u.RawQuery = ""
			return &url.Error{Op: ue.Op, URL: u.String(), Err: ue.Err}
		}
	}
	return err
}

// rateGate spaces requests to one source.
type rateGate struct {
	mu   sync.Mutex
	next time.Time
}

func (g *rateGate) wait(ctx context.Context, spacing time.Duration) error {
	g.mu.Lock()
	now := time.Now()
	at := g.next
	if at.Before(now) {
		at = now
	}
	g.next = at.Add(spacing)
	g.mu.Unlock()
	if d := time.Until(at); d > 0 {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
	return nil
}

// SourceStatus says what one source contributed to a result.
type SourceStatus struct {
	Source string `json:"source"`
	Status string `json:"status"` // ok | stale | skipped | error | not_found
	Detail string `json:"detail,omitempty"`
	Count  int    `json:"count,omitempty"`
}

func statusOf(source string, stale bool, err error, count int) SourceStatus {
	switch {
	case err != nil && isNotFound(err):
		return SourceStatus{Source: source, Status: "not_found"}
	case err != nil:
		return SourceStatus{Source: source, Status: "error", Detail: trimDetail(err.Error())}
	case stale:
		return SourceStatus{Source: source, Status: "stale", Detail: "source unreachable; answer from cache", Count: count}
	}
	return SourceStatus{Source: source, Status: "ok", Count: count}
}

func trimDetail(s string) string {
	if len(s) > 300 {
		return s[:300] + "…"
	}
	return s
}

func complete(st []SourceStatus) bool {
	for _, x := range st {
		if x.Status != "ok" && x.Status != "not_found" {
			return false
		}
	}
	return len(st) > 0
}

func uniqSorted(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}
