package recon

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// MaxHosts caps the names returned by one subdomain lookup; the total is still reported.
const MaxHosts = 2000

// HostName is one name found under a domain, with the sources that know it.
type HostName struct {
	Name    string   `json:"name"`
	Sources []string `json:"sources"`
}

// DNSRecord is one record a scan database saw for a name.
type DNSRecord struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Value    string `json:"value"`
	LastSeen string `json:"last_seen,omitempty"`
}

// SubdomainResult is the answer for one domain.
type SubdomainResult struct {
	Domain    string         `json:"domain"`
	Hosts     []HostName     `json:"hosts"`
	Total     int            `json:"total"`
	Wildcards []string       `json:"wildcards,omitempty"` // *.x names from certificates
	Records   []DNSRecord    `json:"dns_records,omitempty"`
	Sources   []SourceStatus `json:"sources"`
	Complete  bool           `json:"complete"`
	Note      string         `json:"note,omitempty"`
}

// NormalizeDomain lower-cases a domain and strips a scheme, path, port,
// leading "*." and the trailing dot. It returns "" for something that is no domain.
func NormalizeDomain(in string) string {
	d := strings.ToLower(strings.TrimSpace(in))
	if i := strings.Index(d, "://"); i >= 0 {
		d = d[i+3:]
	}
	if i := strings.IndexAny(d, "/?#"); i >= 0 {
		d = d[:i]
	}
	if h, _, err := net.SplitHostPort(d); err == nil {
		d = h
	}
	d = strings.TrimPrefix(strings.TrimSuffix(d, "."), "*.")
	if d == "" || net.ParseIP(d) != nil || !strings.Contains(d, ".") || strings.ContainsAny(d, " @%*\\") {
		return ""
	}
	return d
}

// Subdomains collects host names under domain from every usable source.
func (s *Service) Subdomains(ctx context.Context, domain string) SubdomainResult {
	cfg := s.settings()
	res := SubdomainResult{Domain: NormalizeDomain(domain), Hosts: []HostName{}}
	if res.Domain == "" {
		res.Note = fmt.Sprintf("%q is not a domain name", domain)
		return res
	}
	names := map[string][]string{}
	wild := map[string]bool{}
	add := func(src, name string) {
		name = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
		if strings.HasPrefix(name, "*.") {
			base := name[2:]
			if base == res.Domain || strings.HasSuffix(base, "."+res.Domain) {
				wild[name] = true
				name = base
			} else {
				return
			}
		}
		if name != res.Domain && !strings.HasSuffix(name, "."+res.Domain) {
			return
		}
		if strings.ContainsAny(name, " @*") {
			return
		}
		for _, have := range names[name] {
			if have == src {
				return
			}
		}
		names[name] = append(names[name], src)
	}

	type part struct {
		src     string
		names   []string
		records []DNSRecord
		note    string
		st      SourceStatus
	}
	var runs []func() part
	// Censys is queried per IP only (host_intel): its name search needs a paid plan.
	for _, src := range []string{SourceCrtSh, SourceShodan} {
		if ok, why := cfg.usable(src); !ok {
			res.Sources = append(res.Sources, SourceStatus{Source: src, Status: "skipped", Detail: why})
			continue
		}
		switch src {
		case SourceCrtSh:
			runs = append(runs, func() part {
				ns, stale, err := s.crtsh(ctx, cfg, res.Domain)
				return part{src: src, names: ns, st: statusOf(src, stale, err, len(ns))}
			})
		case SourceShodan:
			runs = append(runs, func() part {
				d, stale, err := s.shodanDomain(ctx, cfg, res.Domain)
				p := part{src: src, st: statusOf(src, stale, err, len(d.Names))}
				p.names, p.records = d.Names, d.Records
				if d.More {
					p.note = "Shodan has more records than its first page (each further page costs a query credit)"
				}
				return p
			})
		}
	}
	parts := make([]part, len(runs))
	done := make(chan struct{}, len(runs))
	for i, run := range runs {
		go func() { parts[i] = run(); done <- struct{}{} }()
	}
	for range runs {
		<-done
	}
	var notes []string
	for _, p := range parts {
		for _, n := range p.names {
			add(p.src, n)
		}
		res.Records = append(res.Records, p.records...)
		res.Sources = append(res.Sources, p.st)
		if p.note != "" {
			notes = append(notes, p.note)
		}
	}
	sort.Slice(res.Sources, func(i, j int) bool { return sourceOrder(res.Sources[i].Source) < sourceOrder(res.Sources[j].Source) })

	for n, srcs := range names {
		sort.Strings(srcs)
		res.Hosts = append(res.Hosts, HostName{Name: n, Sources: srcs})
	}
	sort.Slice(res.Hosts, func(i, j int) bool { return res.Hosts[i].Name < res.Hosts[j].Name })
	res.Total = len(res.Hosts)
	if len(res.Hosts) > MaxHosts {
		res.Hosts = res.Hosts[:MaxHosts]
		notes = append(notes, fmt.Sprintf("list cut to the first %d of %d names", MaxHosts, res.Total))
	}
	for w := range wild {
		res.Wildcards = append(res.Wildcards, w)
	}
	sort.Strings(res.Wildcards)
	if len(res.Records) > MaxHosts {
		res.Records = res.Records[:MaxHosts]
	}
	res.Complete = complete(res.Sources)
	res.Note = strings.Join(notes, "; ")
	return res
}

func sourceOrder(id string) int {
	for i, s := range Sources {
		if s.ID == id {
			return i
		}
	}
	return len(Sources)
}

// ---- crt.sh ----

var (
	crtSpacing  = 12 * time.Second
	crtAttempts = 3
)

// retryable reports overload answers and timeouts worth another try.
func retryable(err error) bool {
	if he, ok := err.(*httpError); ok {
		return he.status == 502 || he.status == 503 || he.status == 504 || he.status == 429
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

type crtEntry struct {
	CommonName string `json:"common_name"`
	NameValue  string `json:"name_value"`
}

// crtsh returns every name from certificates logged for domain and its subdomains.
func (s *Service) crtsh(ctx context.Context, cfg Settings, domain string) ([]string, bool, error) {
	return cached(ctx, s, "crtsh", domain, answerTTL, func() ([]string, error) {
		// Expired certificates stay in: old names often still resolve.
		q := url.Values{"q": {"%." + domain}, "output": {"json"}, "deduplicate": {"Y"}}
		var entries []crtEntry
		var err error
		for attempt := 0; attempt < crtAttempts; attempt++ {
			// crt.sh allows 5 requests per minute per IP and is often overloaded (502/503/504).
			if err = s.gate(SourceCrtSh).wait(ctx, crtSpacing); err != nil {
				return nil, err
			}
			entries = nil
			err = s.doJSON(ctx, cfg.Proxy, http.MethodGet, s.base(SourceCrtSh, "https://crt.sh")+"/?"+q.Encode(), nil, nil, &entries)
			if err == nil || !retryable(err) {
				break
			}
		}
		if err != nil {
			return nil, err
		}
		var out []string
		for _, e := range entries {
			out = append(out, strings.Split(strings.ToLower(e.NameValue), "\n")...)
			out = append(out, strings.ToLower(e.CommonName))
		}
		return uniqSorted(out), nil
	})
}
