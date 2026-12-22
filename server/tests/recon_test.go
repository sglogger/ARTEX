//go:build ignore

package server

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/recon"
)

func TestReconGate(t *testing.T) {
	block := []db.AssetInterceptRule{{Enabled: true, Kind: "fuzzy_domain", Pattern: "gov.example"}}
	allow := []db.AssetInterceptRule{{Enabled: true, Kind: "fuzzy_domain", Pattern: "shop.example"}, {Enabled: true, Kind: "cidr", Pattern: "203.0.113.0/24"}}
	cases := []struct {
		url   string
		block []db.AssetInterceptRule
		allow []db.AssetInterceptRule
		ok    bool
	}{
		{"https://www.shop.example/login", block, allow, true},
		{"https://203.0.113.9:8443/", block, allow, true},
		{"https://other.example/", block, allow, false},      // outside the allowlist
		{"https://portal.gov.example/", block, nil, false},   // blocked
		{"https://portal.gov.example/", block, allow, false}, // block wins over allow
		{"https://anything.example/", nil, nil, true},        // no rules: no gate
	}
	for _, c := range cases {
		u, _ := url.Parse(c.url)
		err := reconGate(c.block, c.allow, u)
		if (err == nil) != c.ok {
			t.Errorf("%s: err=%v want ok=%v", c.url, err, c.ok)
		}
	}
}

func TestValidServiceURL(t *testing.T) {
	for raw, ok := range map[string]bool{
		"http://flaresolverr:8191":  true,
		"https://fs.internal/":      true,
		"ftp://flaresolverr:8191":   false,
		"flaresolverr:8191":         false,
		"http://user:pw@fs:8191":    false,
		"http://fs:8191/?token=abc": false,
		"":                          false,
	} {
		if err := validServiceURL(raw); (err == nil) != ok {
			t.Errorf("%q: err=%v want ok=%v", raw, err, ok)
		}
	}
}

func reconTestServer(t *testing.T) *Server {
	t.Helper()
	dsn, _, err := db.DSN()
	if err != nil {
		t.Skip("postgres unavailable")
	}
	pg, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.Close() })
	keys := []string{settingReconSources, reconSeedFlag}
	for _, src := range recon.Sources {
		keys = append(keys, settingReconKeyPrefix+src.ID)
	}
	cleanup := func() {
		for _, k := range keys {
			_, _ = pg.Exec(`DELETE FROM settings WHERE key=$1`, k)
		}
		_, _ = pg.Exec(`DELETE FROM tools WHERE key IN ('recon_subdomains','recon_host','flaresolverr_fetch')`)
	}
	cleanup()
	t.Cleanup(cleanup)
	return &Server{m: &Manager{pg: pg, dir: t.TempDir()}}
}

func putReconJSON(t *testing.T, s *Server, body string) (int, map[string]any) {
	t.Helper()
	w := httptest.NewRecorder()
	s.putRecon(w, httptest.NewRequest("PUT", "/api/settings/recon", strings.NewReader(body)))
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestReconSettingsRoundTrip(t *testing.T) {
	s := reconTestServer(t)
	code, out := putReconJSON(t, s, `{"enabled":{"crtsh":false},"keys":{"shodan":"secret-key","flaresolverr":"http://flaresolverr:8191"}}`)
	if code != 200 {
		t.Fatalf("status %d %v", code, out)
	}
	if row := sourceRow(t, out, "crtsh"); row["enabled"] != false {
		t.Errorf("crtsh should be disabled: %v", row)
	}
	if row := sourceRow(t, out, "shodan"); row["key_set"] != true || row["value"] != nil {
		t.Errorf("shodan key must be set and not echoed: %v", row)
	}
	if row := sourceRow(t, out, "flaresolverr"); row["value"] != "http://flaresolverr:8191" {
		t.Errorf("the service URL is shown back: %v", row)
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "secret-key") {
		t.Fatal("the API key must never be echoed back")
	}
	if code, _ := putReconJSON(t, s, `{"keys":{"crtsh":"x"}}`); code != 400 {
		t.Errorf("key for a keyless source accepted: %d", code)
	}
	if code, _ := putReconJSON(t, s, `{"keys":{"flaresolverr":"http://u:p@fs:8191"}}`); code != 400 {
		t.Errorf("URL with credentials accepted: %d", code)
	}
	if code, _ := putReconJSON(t, s, `{"enabled":{"nvd":true}}`); code != 400 {
		t.Errorf("unknown source accepted: %d", code)
	}
	if _, out = putReconJSON(t, s, `{"keys":{"shodan":""}}`); sourceRow(t, out, "shodan")["key_set"] != false {
		t.Error(`"" must clear the key`)
	}
}

func TestSeedReconToolsBindsDefaultsOnce(t *testing.T) {
	s := reconTestServer(t)
	s.seedReconTools()
	host, _ := s.m.pg.GetTool("recon_host")
	if host == nil || !contains(host.Agents, "planner") || !contains(host.Agents, researcherAgentKey) {
		t.Fatalf("recon_host bindings %v", host)
	}
	fetch, _ := s.m.pg.GetTool("flaresolverr_fetch")
	if fetch == nil || !contains(fetch.Agents, "worker") || contains(fetch.Agents, "planner") || contains(fetch.Agents, researcherAgentKey) {
		t.Fatalf("flaresolverr_fetch bindings %v", fetch)
	}
	if err := s.m.pg.RemoveAgentFromTool("worker", "recon_host"); err != nil {
		t.Fatal(err)
	}
	s.seedReconTools()
	if again, _ := s.m.pg.GetTool("recon_host"); contains(again.Agents, "worker") {
		t.Error("seed re-bound a tool the user had unbound")
	}
}
