//go:build ignore

package recon

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func testService(t *testing.T, cfg Settings, bases map[string]string) *Service {
	t.Helper()
	crtSpacing = 0
	s := New(func() Settings { return cfg }, t.TempDir())
	s.BaseURL = bases
	return s
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func TestNormalizeDomain(t *testing.T) {
	for in, want := range map[string]string{
		"Example.COM":                  "example.com",
		"https://www.example.com/a?b":  "www.example.com",
		"*.example.com.":               "example.com",
		"example.com:8443":             "example.com",
		"10.0.0.1":                     "",
		"localhost":                    "",
		"user@example.com":             "",
		"  sub.example.co.uk  ":        "sub.example.co.uk",
		"http://[2001:db8::1]:80/path": "",
	} {
		if got := NormalizeDomain(in); got != want {
			t.Errorf("NormalizeDomain(%q)=%q want %q", in, got, want)
		}
	}
}

func fakeCrtSh(t *testing.T, fails int32) (*httptest.Server, *int32) {
	t.Helper()
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if n <= fails {
			http.Error(w, "busy", http.StatusBadGateway)
			return
		}
		if r.URL.Query().Get("q") != "%.example.com" || r.URL.Query().Get("output") != "json" {
			t.Errorf("unexpected crt.sh query %s", r.URL.RawQuery)
		}
		writeJSON(w, []map[string]any{
			{"common_name": "www.example.com", "name_value": "www.example.com\n*.dev.example.com\nadmin@example.com"},
			{"common_name": "example.com", "name_value": "example.com\nmail.EXAMPLE.com\nevil-example.com\nexample.com.attacker.net"},
		})
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestSubdomainsMergesSourcesAndFilters(t *testing.T) {
	crt, _ := fakeCrtSh(t, 0)
	shodan := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/dns/domain/example.com" || r.URL.Query().Get("key") != "sk" {
			t.Errorf("unexpected Shodan call %s", r.URL)
		}
		writeJSON(w, map[string]any{
			"domain": "example.com", "subdomains": []string{"www", "vpn"}, "more": true,
			"data": []map[string]any{{"subdomain": "vpn", "type": "A", "value": "203.0.113.7", "last_seen": "2026-12-01"}, {"subdomain": "", "type": "MX", "value": "mx.example.net"}},
		})
	}))
	defer shodan.Close()
	s := testService(t, Settings{Keys: map[string]string{SourceShodan: "sk"}}, map[string]string{SourceCrtSh: crt.URL, SourceShodan: shodan.URL})

	res := s.Subdomains(context.Background(), "https://Example.com/")
	if res.Domain != "example.com" {
		t.Fatalf("domain %q", res.Domain)
	}
	got := map[string][]string{}
	for _, h := range res.Hosts {
		got[h.Name] = h.Sources
	}
	want := map[string][]string{
		"example.com":      {SourceCrtSh, SourceShodan},
		"www.example.com":  {SourceCrtSh, SourceShodan},
		"mail.example.com": {SourceCrtSh},
		"dev.example.com":  {SourceCrtSh},
		"vpn.example.com":  {SourceShodan},
	}
	if len(got) != len(want) {
		t.Fatalf("hosts %v, want %v", got, want)
	}
	for n, srcs := range want {
		if strings.Join(got[n], ",") != strings.Join(srcs, ",") {
			t.Errorf("%s sources %v want %v", n, got[n], srcs)
		}
	}
	if len(res.Wildcards) != 1 || res.Wildcards[0] != "*.dev.example.com" {
		t.Errorf("wildcards %v", res.Wildcards)
	}
	if len(res.Records) != 2 || res.Records[0].Name != "vpn.example.com" || res.Records[1].Name != "example.com" {
		t.Errorf("records %+v", res.Records)
	}
	if !res.Complete || !strings.Contains(res.Note, "more records") {
		t.Errorf("complete=%v note=%q sources=%+v", res.Complete, res.Note, res.Sources)
	}
}

func TestSubdomainsSkipsUnconfiguredSources(t *testing.T) {
	crt, _ := fakeCrtSh(t, 0)
	s := testService(t, Settings{Enabled: map[string]bool{SourceCrtSh: false}}, map[string]string{SourceCrtSh: crt.URL})
	res := s.Subdomains(context.Background(), "example.com")
	if len(res.Hosts) != 0 || res.Complete {
		t.Fatalf("expected nothing usable: %+v", res)
	}
	st := map[string]SourceStatus{}
	for _, x := range res.Sources {
		st[x.Source] = x
	}
	if st[SourceCrtSh].Status != "skipped" || st[SourceShodan].Detail != "no API key configured" {
		t.Errorf("statuses %+v", res.Sources)
	}
	if bad := s.Subdomains(context.Background(), "192.0.2.1"); bad.Note == "" || len(bad.Sources) != 0 {
		t.Errorf("an IP is no domain: %+v", bad)
	}
}

func TestCrtShRetriesOverload(t *testing.T) {
	crt, calls := fakeCrtSh(t, 2)
	s := testService(t, Settings{}, map[string]string{SourceCrtSh: crt.URL})
	res := s.Subdomains(context.Background(), "example.com")
	if *calls != 3 || res.Sources[0].Status != "ok" {
		t.Fatalf("calls=%d sources=%+v", *calls, res.Sources)
	}
	crt2, calls2 := fakeCrtSh(t, 99)
	s2 := testService(t, Settings{}, map[string]string{SourceCrtSh: crt2.URL})
	res2 := s2.Subdomains(context.Background(), "example.com")
	if *calls2 != int32(crtAttempts) || res2.Sources[0].Status != "error" {
		t.Errorf("calls=%d sources=%+v", *calls2, res2.Sources)
	}
}

func TestStaleAnswerWhenSourceFails(t *testing.T) {
	var down atomic.Bool
	crt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down.Load() {
			http.Error(w, "nope", http.StatusInternalServerError)
			return
		}
		writeJSON(w, []map[string]any{{"common_name": "a.example.com", "name_value": "a.example.com"}})
	}))
	defer crt.Close()
	s := testService(t, Settings{}, map[string]string{SourceCrtSh: crt.URL})
	if res := s.Subdomains(context.Background(), "example.com"); res.Sources[0].Status != "ok" {
		t.Fatalf("first lookup %+v", res.Sources)
	}
	// Age the cached entry past its TTL so the next lookup asks the source again.
	s.mu.Lock()
	for k, b := range s.blobs {
		b.at = b.at.Add(-2 * answerTTL)
		s.blobs[k] = b
	}
	s.mu.Unlock()
	down.Store(true)
	res := s.Subdomains(context.Background(), "example.com")
	if res.Sources[0].Status != "stale" || len(res.Hosts) != 1 {
		t.Fatalf("expected the stale copy: %+v", res)
	}
}

func TestShodanKeyNotInErrors(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close() // connection refused
	s := testService(t, Settings{Keys: map[string]string{SourceShodan: "very-secret"}}, map[string]string{SourceShodan: srv.URL})
	res := s.HostIntel(context.Background(), []string{"8.8.8.8"})
	raw, _ := json.Marshal(res)
	if strings.Contains(string(raw), "very-secret") {
		t.Fatalf("API key leaked into the result: %s", raw)
	}
	if res[0].Sources[0].Status != "error" {
		t.Errorf("status %+v", res[0].Sources)
	}
}

func TestHostIntelMergesShodanAndCensys(t *testing.T) {
	shodan := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"ip_str": "8.8.8.8", "org": "Example Org", "asn": "AS15169", "country_name": "US", "ports": []int{22, 443},
			"hostnames": []string{"dns.example"}, "vulns": []string{"CVE-2023-1111"}, "last_update": "2026-12-01T00:00:00",
			"data": []map[string]any{
				{"port": 443, "transport": "tcp", "product": "nginx", "version": "1.18.0", "cpe23": []string{"cpe:2.3:a:f5:nginx:1.18.0"},
					"data": "HTTP/1.1 200 OK", "_shodan": map[string]any{"module": "https"}, "http": map[string]any{"title": "Welcome"},
					"ssl": map[string]any{"cert": map[string]any{"subject": map[string]any{"CN": "dns.example"}}}},
				{"port": 22, "transport": "tcp", "product": "OpenSSH", "version": "8.9p1", "_shodan": map[string]any{"module": "ssh"}},
			},
		})
	}))
	defer shodan.Close()
	var auth, org, path string
	censys := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, org, path = r.Header.Get("Authorization"), r.Header.Get("X-Organization-ID"), r.URL.Path
		writeJSON(w, map[string]any{"result": map[string]any{"resource": map[string]any{
			"ip":                "8.8.8.8",
			"autonomous_system": map[string]any{"asn": 15169, "name": "GOOGLE"},
			"dns":               map[string]any{"names": []string{"other.example"}},
			"services": []map[string]any{
				{"port": 443, "transport_protocol": "TCP", "protocol": "HTTP", "software": []map[string]any{{"product": "nginx", "version": "1.18.0", "cpe": "cpe:2.3:a:f5:nginx:1.18.0:*"}},
					"vulns": []map[string]any{{"id": "CVE-2023-2222"}}},
				{"port": 53, "transport_protocol": "UDP", "protocol": "DNS"},
			},
		}}})
	}))
	defer censys.Close()
	s := testService(t, Settings{Keys: map[string]string{SourceShodan: "sk", SourceCensys: "pat_123:org-1"}},
		map[string]string{SourceShodan: shodan.URL, SourceCensys: censys.URL})

	res := s.HostIntel(context.Background(), []string{" 8.8.8.8 "})[0]
	if auth != "Bearer pat_123" || org != "org-1" || path != "/v3/global/asset/host/8.8.8.8" {
		t.Errorf("Censys request auth=%q org=%q path=%q", auth, org, path)
	}
	if !res.Complete || len(res.Sources) != 2 {
		t.Fatalf("sources %+v", res.Sources)
	}
	if jsonOf(res.Ports) != "[22,53,443]" {
		t.Errorf("ports %v", res.Ports)
	}
	if len(res.Services) != 3 {
		t.Fatalf("services %+v", res.Services)
	}
	https := res.Services[2]
	if https.Port != 443 || strings.Join(https.Sources, ",") != "censys,shodan" || https.HTTPTitle != "Welcome" || https.TLSSubject != "dns.example" || len(https.CPE) != 2 {
		t.Errorf("merged 443 %+v", https)
	}
	if res.Services[1].Transport != "udp" {
		t.Errorf("Censys transport should be lower-cased: %+v", res.Services[1])
	}
	if strings.Join(res.Vulns, ",") != "CVE-2023-1111,CVE-2023-2222" || strings.Join(res.Hostnames, ",") != "dns.example,other.example" {
		t.Errorf("vulns %v hostnames %v", res.Vulns, res.Hostnames)
	}
	if res.Org != "Example Org" || res.ASN != "AS15169" {
		t.Errorf("org %q asn %q", res.Org, res.ASN)
	}
}

func jsonOf(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestHostIntelInputChecks(t *testing.T) {
	s := testService(t, Settings{Keys: map[string]string{SourceShodan: "sk"}}, nil)
	res := s.HostIntel(context.Background(), []string{"10.1.2.3", "not-an-ip"})
	if res[0].Note == "" || len(res[0].Sources) != 0 || res[1].Note == "" {
		t.Errorf("private and invalid addresses must not be looked up: %+v", res)
	}
	none := testService(t, Settings{}, nil).HostIntel(context.Background(), []string{"8.8.8.8"})[0]
	if !strings.Contains(none.Note, "no scan database") || none.Complete {
		t.Errorf("unconfigured: %+v", none)
	}
}

type fsCall struct {
	Cmd      string          `json:"cmd"`
	Session  string          `json:"session"`
	URL      string          `json:"url"`
	PostData string          `json:"postData"`
	Proxy    json.RawMessage `json:"proxy"`
}

func fakeFlareSolverr(t *testing.T) (*httptest.Server, func() []fsCall) {
	t.Helper()
	var mu sync.Mutex
	var calls []fsCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/" {
			writeJSON(w, map[string]any{"msg": "FlareSolverr is ready!", "version": "3.5.2"})
			return
		}
		b, _ := io.ReadAll(r.Body)
		var c fsCall
		_ = json.Unmarshal(b, &c)
		mu.Lock()
		calls = append(calls, c)
		mu.Unlock()
		switch c.Cmd {
		case "sessions.create":
			writeJSON(w, map[string]any{"status": "ok", "session": "s-1"})
		case "sessions.destroy":
			writeJSON(w, map[string]any{"status": "ok"})
		default:
			if strings.Contains(c.URL, "blocked") {
				w.WriteHeader(500)
				writeJSON(w, map[string]any{"status": "error", "message": "Error: Cloudflare has blocked this request."})
				return
			}
			writeJSON(w, map[string]any{"status": "ok", "message": "Challenge solved!", "solution": map[string]any{
				"url": c.URL + "?final", "status": 200, "headers": map[string]any{}, "response": strings.Repeat("é", 50),
				"userAgent": "Mozilla/5.0 Test", "cookies": []map[string]any{{"name": "cf_clearance", "value": "abc"}, {"name": "sid", "value": "1"}},
			}})
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() []fsCall { mu.Lock(); defer mu.Unlock(); return append([]fsCall(nil), calls...) }
}

func TestFlareSolverrFetch(t *testing.T) {
	srv, calls := fakeFlareSolverr(t)
	s := testService(t, Settings{Keys: map[string]string{SourceFlareSolverr: srv.URL + "/"}, TargetProxy: "socks5://proxy.local:1080"}, nil)
	res, err := s.Fetch(context.Background(), FetchRequest{URL: "https://target.example/login", MaxBody: 10})
	if err != nil {
		t.Fatal(err)
	}
	if res.CookieHeader != "cf_clearance=abc; sid=1" || res.UserAgent != "Mozilla/5.0 Test" || res.Message != "Challenge solved!" {
		t.Errorf("result %+v", res)
	}
	if !res.Truncated || res.BodyChars != 50 || res.Body != strings.Repeat("é", 10) {
		t.Errorf("body cut by characters: chars=%d truncated=%v body=%q", res.BodyChars, res.Truncated, res.Body)
	}
	c := calls()
	if len(c) != 1 || c[0].Cmd != "request.get" || string(c[0].Proxy) != `{"url":"socks5://proxy.local:1080"}` {
		t.Errorf("calls %+v", c)
	}
}

func TestFlareSolverrProxyCredentialsUseSession(t *testing.T) {
	srv, calls := fakeFlareSolverr(t)
	s := testService(t, Settings{Keys: map[string]string{SourceFlareSolverr: srv.URL}, TargetProxy: "http://u:p%40ss@proxy.local:3128"}, nil)
	if _, err := s.Fetch(context.Background(), FetchRequest{URL: "https://target.example/", Method: "post", PostData: "a=1"}); err != nil {
		t.Fatal(err)
	}
	c := calls()
	if len(c) != 3 || c[0].Cmd != "sessions.create" || c[1].Cmd != "request.post" || c[1].Session != "s-1" || c[1].PostData != "a=1" || c[2].Cmd != "sessions.destroy" {
		t.Fatalf("calls %+v", c)
	}
	if string(c[0].Proxy) != `{"url":"http://proxy.local:3128","username":"u","password":"p@ss"}` || len(c[1].Proxy) != 0 {
		t.Errorf("proxy create=%s request=%s", c[0].Proxy, c[1].Proxy)
	}
}

func TestFlareSolverrErrors(t *testing.T) {
	srv, _ := fakeFlareSolverr(t)
	s := testService(t, Settings{Keys: map[string]string{SourceFlareSolverr: srv.URL}}, nil)
	if _, err := s.Fetch(context.Background(), FetchRequest{URL: "https://blocked.example/"}); err == nil || !strings.Contains(err.Error(), "Cloudflare has blocked") {
		t.Errorf("error %v", err)
	}
	for _, bad := range []FetchRequest{{URL: "ftp://x.example/"}, {URL: "/relative"}, {URL: "https://x.example/", Method: "PUT"}, {URL: "https://x.example/", PostData: "a=1"}} {
		if _, err := s.Fetch(context.Background(), bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	off := testService(t, Settings{}, nil)
	if _, err := off.Fetch(context.Background(), FetchRequest{URL: "https://x.example/"}); err == nil || !strings.Contains(err.Error(), "no service URL") {
		t.Errorf("unconfigured: %v", err)
	}
}

func TestTestSource(t *testing.T) {
	var paths []string
	censys := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		writeJSON(w, map[string]any{"result": map[string]any{"balance": 97}})
	}))
	defer censys.Close()
	fs, _ := fakeFlareSolverr(t)
	shodan := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") != "form-key" {
			w.WriteHeader(401)
			_, _ = io.WriteString(w, "<h1>401 Unauthorized</h1>")
			return
		}
		writeJSON(w, map[string]any{"plan": "dev", "query_credits": 100})
	}))
	defer shodan.Close()
	s := testService(t, Settings{Keys: map[string]string{SourceShodan: "stored"}, Enabled: map[string]bool{SourceCensys: false}},
		map[string]string{SourceCensys: censys.URL, SourceShodan: shodan.URL})
	ctx := context.Background()

	if d, err := s.TestSource(ctx, SourceCensys, "pat"); err != nil || d != "97 credits left" {
		t.Errorf("censys free: %q %v", d, err)
	}
	if _, err := s.TestSource(ctx, SourceCensys, "pat:org-9"); err != nil {
		t.Error(err)
	}
	if strings.Join(paths, " ") != "/v3/accounts/users/credits /v3/accounts/organizations/org-9/credits" {
		t.Errorf("censys paths %v", paths)
	}
	if _, err := s.TestSource(ctx, SourceShodan, ""); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("the stored bad key must fail: %v", err)
	}
	if d, err := s.TestSource(ctx, SourceShodan, "form-key"); err != nil || !strings.Contains(d, "100 query credits") {
		t.Errorf("shodan with form key: %q %v", d, err)
	}
	if d, err := s.TestSource(ctx, SourceFlareSolverr, fs.URL); err != nil || !strings.Contains(d, "3.5.2") {
		t.Errorf("flaresolverr: %q %v", d, err)
	}
	if _, err := s.TestSource(ctx, "nope", ""); err == nil {
		t.Error("unknown source accepted")
	}
	if _, err := s.TestSource(ctx, SourceCensys, ""); err == nil {
		t.Error("censys without a token must fail")
	}
}
