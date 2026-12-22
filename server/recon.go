package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/recon"
	actool "github.com/Autumn-27/norma/tool"
)

const (
	settingReconSources   = "recon_sources"  // JSON {source: enabled}
	settingReconKeyPrefix = "recon_key_"     // + source id (API key or service URL)
	reconSeedFlag         = "recon_tools_v1" // one-off default bindings on existing DBs
)

// reconAgents receive the passive lookup tools by default; reconFetchAgents
// (the agents that touch targets) also get flaresolverr_fetch.
var (
	reconAgents      = []string{"mainagent", "planner", "worker", "pentest", "auto", researcherAgentKey}
	reconFetchAgents = []string{"worker", "pentest", "auto"}
)

var (
	reconOnce sync.Once
	reconSvc  *recon.Service
)

// recon returns the process-wide service; settings are read per call so UI
// changes apply without a restart.
func (s *Server) recon() *recon.Service {
	reconOnce.Do(func() {
		reconSvc = recon.New(s.reconSettings, filepath.Join(s.m.dir, "recon"))
	})
	return reconSvc
}

func (s *Server) reconSettings() recon.Settings {
	cfg := recon.Settings{Enabled: map[string]bool{}, Keys: map[string]string{}}
	if raw, ok, _ := s.m.pg.GetSetting(settingReconSources); ok && strings.TrimSpace(raw) != "" {
		if err := json.Unmarshal([]byte(raw), &cfg.Enabled); err != nil {
			log.Printf("[recon] ignoring malformed %s: %v", settingReconSources, err)
		}
	}
	for _, src := range recon.Sources {
		if src.Key == recon.KeyNone {
			continue
		}
		if v, ok, _ := s.m.pg.GetSetting(settingReconKeyPrefix + src.ID); ok {
			cfg.Keys[src.ID] = v
		}
	}
	// OSINT lookups are research traffic: the web-search egress proxy, never the
	// recording proxy. FlareSolverr's browser talks to the target, so it gets the
	// global egress proxy every other target request uses.
	_, _, _, _, cfg.Proxy = s.m.WebSearch()
	cfg.TargetProxy = s.m.GlobalProxy()
	return cfg
}

func (s *Server) reconTools() []actool.CoreTool {
	return []actool.CoreTool{s.toolReconSubdomains(), s.toolReconHost(), s.toolFlareSolverrFetch()}
}

const reconDiscipline = " Results are passive third-party data, possibly outdated: confirm a name resolves or a service answers before treating it as live, " +
	"and insert assets only when they are in scope. Check each source status: an empty list is only conclusive when complete=true."

func (s *Server) toolReconSubdomains() actool.CoreTool {
	return roTool("recon_subdomains",
		"Passively enumerate host names under a domain from certificate transparency logs (crt.sh) and Shodan DNS data, without contacting the target. "+
			"Returns names with the sources that know them, wildcard certificate names and DNS records seen by Shodan."+reconDiscipline,
		objSchema(map[string]any{
			"domain": strParam("registrable domain or sub-domain, e.g. example.com"),
		}, "domain"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Domain string `json:"domain"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("invalid input: " + err.Error()), nil
			}
			if strings.TrimSpace(a.Domain) == "" {
				return actool.Errorf("domain must not be empty"), nil
			}
			return jsonResult(s.recon().Subdomains(ctx, a.Domain))
		})
}

func (s *Server) toolReconHost() actool.CoreTool {
	return roTool("recon_host",
		"Look IP addresses up in internet scan databases (Shodan, Censys) without contacting them: open ports, service banners, products and versions, "+
			"TLS names, hosting organisation and CVE tags. Feed detected product versions to vuln_lookup; the CVE tags are unverified leads."+reconDiscipline,
		objSchema(map[string]any{
			"ips": map[string]any{"type": "array", "items": map[string]any{"type": "string"},
				"description": fmt.Sprintf("public IPv4/IPv6 addresses, max %d; resolve host names first", recon.MaxIPs)},
		}, "ips"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				IPs []string `json:"ips"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("invalid input: " + err.Error()), nil
			}
			if len(a.IPs) == 0 {
				return actool.Errorf("ips must not be empty"), nil
			}
			return jsonResult(map[string]any{"results": s.recon().HostIntel(ctx, a.IPs)})
		})
}

func (s *Server) toolFlareSolverrFetch() actool.CoreTool {
	return wrTool("flaresolverr_fetch",
		"Load a page that is behind a bot-protection challenge (Cloudflare and similar) in FlareSolverr's real browser. Use it only after a normal request "+
			"returned a challenge page. Returns the HTML, the cookies (e.g. cf_clearance) and the browser's user agent: continue with curl through the "+
			"recording proxy, sending both the Cookie header and that exact User-Agent, so later traffic is recorded. "+
			"The fetch itself is not recorded by the traffic proxy, and FlareSolverr reports no real status code or headers. "+
			"The URL must be in scope; out-of-scope URLs are refused.",
		objSchema(map[string]any{
			"url":       strParam("absolute http(s) URL"),
			"method":    map[string]any{"type": "string", "enum": []string{"GET", "POST"}, "description": "default GET"},
			"post_data": strParam("application/x-www-form-urlencoded body for POST, e.g. a=1&b=2"),
			"max_body":  map[string]any{"type": "integer", "description": fmt.Sprintf("characters of HTML to return (default %d, max %d)", recon.DefaultFetchBody, recon.MaxFetchBody)},
			"timeout":   map[string]any{"type": "integer", "description": "seconds to solve the challenge (default 60, max 180)"},
		}, "url"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var req recon.FetchRequest
			if err := json.Unmarshal(in, &req); err != nil {
				return actool.Errorf("invalid input: " + err.Error()), nil
			}
			if err := s.reconScopeCheck(agent.RunInfoFrom(ctx).TaskID, req.URL); err != nil {
				return actool.Errorf(err.Error()), nil
			}
			res, err := s.recon().Fetch(ctx, req)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(res)
		})
}

// reconScopeCheck applies the asset gate (global and task block rules, then the
// task allowlist) to a URL before FlareSolverr fetches it. Unlike asset
// insertion it fails closed: without the rules there is no fetch.
func (s *Server) reconScopeCheck(taskID int64, raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" {
		return fmt.Errorf("url must be an absolute http(s) URL")
	}
	block, err := s.m.pg.ListAssetInterceptRules()
	if err != nil {
		return fmt.Errorf("scope rules could not be loaded, fetch refused: %v", err)
	}
	var allow []db.AssetInterceptRule
	if taskID > 0 {
		tb, ta, err := s.m.pg.Assets().TaskInterceptRulesSplit(taskID)
		if err != nil {
			return fmt.Errorf("task scope rules could not be loaded, fetch refused: %v", err)
		}
		block, allow = append(block, tb...), ta
	}
	return reconGate(block, allow, u)
}

func reconGate(block, allow []db.AssetInterceptRule, u *url.URL) error {
	var domains, ips []string
	if h := u.Hostname(); net.ParseIP(h) != nil {
		ips = []string{h}
	} else {
		domains = []string{strings.ToLower(h)}
	}
	if d := db.EvaluateAssetGate(block, allow, domains, ips, []string{u.String()}); !d.Allowed {
		return fmt.Errorf("%s %s; fetch refused", u.Hostname(), d.Reason)
	}
	return nil
}

// seedReconTools seeds the host tools; the flag-guarded pass binds the default
// agents once without overriding later manual unbinds.
func (s *Server) seedReconTools() {
	lookups, _ := json.Marshal(reconAgents)
	fetchers, _ := json.Marshal(reconFetchAgents)
	for _, t := range s.reconTools() {
		schema, _ := json.Marshal(t.InputSchema())
		bind := lookups
		if t.Name() == "flaresolverr_fetch" {
			bind = fetchers
		}
		if err := s.m.pg.SeedTool(t.Name(), t.Description(), schema, bind); err != nil {
			log.Printf("[recon] seed %s failed: %v", t.Name(), err)
		}
	}
	if v, _, _ := s.m.pg.GetSetting(reconSeedFlag); v == "true" {
		return
	}
	bindings := map[string][]string{"recon_subdomains": reconAgents, "recon_host": reconAgents, "flaresolverr_fetch": reconFetchAgents}
	for key, agents := range bindings {
		for _, ag := range agents {
			if err := s.m.pg.AddAgentToToolBinding(ag, []string{key}); err != nil {
				log.Printf("[recon] bind %s to %s failed: %v", key, ag, err)
				return
			}
		}
	}
	_ = s.m.pg.SetSetting(reconSeedFlag, "true")
}

// ---- settings API ----

type reconSourceDTO struct {
	recon.SourceInfo
	Enabled bool `json:"enabled"`
	KeySet  bool `json:"key_set"`
	// Value echoes a service URL (never an API key), so the form can show it.
	Value string `json:"value,omitempty"`
}

func (s *Server) reconPayload() map[string]any {
	cfg := s.reconSettings()
	out := make([]reconSourceDTO, 0, len(recon.Sources))
	for _, src := range recon.Sources {
		on, ok := cfg.Enabled[src.ID]
		d := reconSourceDTO{SourceInfo: src, Enabled: !ok || on, KeySet: strings.TrimSpace(cfg.Keys[src.ID]) != ""}
		if src.Key == recon.KeyURL {
			d.Value = strings.TrimSpace(cfg.Keys[src.ID])
		}
		out = append(out, d)
	}
	return map[string]any{"sources": out, "cache": s.recon().CacheStats()}
}

func (s *Server) getRecon(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.reconPayload())
}

// putRecon updates per-source switches and keys/URLs. A key of null leaves the
// stored value untouched, "" clears it; API keys are never echoed back.
func (s *Server) putRecon(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled map[string]bool    `json:"enabled"`
		Keys    map[string]*string `json:"keys"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	for id := range req.Enabled {
		if _, ok := recon.SourceByID(id); !ok {
			writeErr(w, 400, "unknown source "+id)
			return
		}
	}
	for id, key := range req.Keys {
		info, ok := recon.SourceByID(id)
		if !ok || info.Key == recon.KeyNone {
			writeErr(w, 400, "source "+id+" takes no key")
			return
		}
		if key != nil && info.Key == recon.KeyURL && strings.TrimSpace(*key) != "" {
			if err := validServiceURL(*key); err != nil {
				writeErr(w, 400, err.Error())
				return
			}
		}
	}
	if len(req.Enabled) > 0 {
		cur := s.reconSettings().Enabled
		for id, on := range req.Enabled {
			cur[id] = on
		}
		raw, _ := json.Marshal(cur)
		if err := s.m.pg.SetSetting(settingReconSources, string(raw)); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	for id, key := range req.Keys {
		if key == nil {
			continue
		}
		if err := s.m.pg.SetSetting(settingReconKeyPrefix+id, strings.TrimSpace(*key)); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	writeJSON(w, 200, s.reconPayload())
}

// validServiceURL accepts a plain http(s) base URL without credentials or query.
func validServiceURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" {
		return fmt.Errorf("service URL must look like http://host:port")
	}
	return nil
}

// testRecon checks one source; an unsaved key or URL from the form may be supplied.
func (s *Server) testRecon(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Source string `json:"source"`
		Key    string `json:"key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if info, ok := recon.SourceByID(req.Source); ok && info.Key == recon.KeyURL && strings.TrimSpace(req.Key) != "" {
		if err := validServiceURL(req.Key); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
	defer cancel()
	start := time.Now()
	detail, err := s.recon().TestSource(ctx, req.Source, req.Key)
	res := map[string]any{"ok": err == nil, "detail": detail, "elapsed_ms": time.Since(start).Milliseconds()}
	if err != nil {
		res["error"] = err.Error()
	}
	writeJSON(w, 200, res)
}

func (s *Server) clearReconCache(w http.ResponseWriter, r *http.Request) {
	if err := s.recon().ClearCache(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, s.reconPayload())
}
