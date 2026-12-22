package recon

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strings"
)

// MaxIPs caps the addresses of one host lookup.
const MaxIPs = 10

const maxBanner = 600

// ServiceRecord is one exposed service a scan database saw on an IP.
type ServiceRecord struct {
	Port       int      `json:"port"`
	Transport  string   `json:"transport,omitempty"` // tcp | udp
	Protocol   string   `json:"protocol,omitempty"`  // http, ssh, … as the source labels it
	Product    string   `json:"product,omitempty"`
	Version    string   `json:"version,omitempty"`
	CPE        []string `json:"cpe,omitempty"`
	HTTPTitle  string   `json:"http_title,omitempty"`
	HTTPServer string   `json:"http_server,omitempty"`
	TLSSubject string   `json:"tls_subject_cn,omitempty"`
	Hostnames  []string `json:"hostnames,omitempty"`
	Banner     string   `json:"banner,omitempty"`
	LastSeen   string   `json:"last_seen,omitempty"`
	Sources    []string `json:"sources"`
}

// HostResult is what the scan databases know about one IP.
type HostResult struct {
	IP        string          `json:"ip"`
	Hostnames []string        `json:"hostnames,omitempty"`
	Org       string          `json:"org,omitempty"`
	ASN       string          `json:"asn,omitempty"`
	OS        string          `json:"os,omitempty"`
	Country   string          `json:"country,omitempty"`
	City      string          `json:"city,omitempty"`
	Ports     []int           `json:"ports"`
	Services  []ServiceRecord `json:"services"`
	// Vulns are CVE ids the scan databases tagged from banners/versions:
	// unverified leads, not findings.
	Vulns    []string       `json:"vulns_unverified,omitempty"`
	Tags     []string       `json:"tags,omitempty"`
	LastSeen string         `json:"last_seen,omitempty"`
	Sources  []SourceStatus `json:"sources"`
	Complete bool           `json:"complete"`
	Note     string         `json:"note,omitempty"`
}

// HostIntel looks each IP up in every usable scan database and merges the answers.
func (s *Service) HostIntel(ctx context.Context, ips []string) []HostResult {
	if len(ips) > MaxIPs {
		ips = ips[:MaxIPs]
	}
	out := make([]HostResult, len(ips))
	for i, raw := range ips {
		out[i] = s.hostIntel(ctx, strings.TrimSpace(raw))
	}
	return out
}

func (s *Service) hostIntel(ctx context.Context, raw string) HostResult {
	cfg := s.settings()
	ip := net.ParseIP(raw)
	if ip == nil {
		return HostResult{IP: raw, Ports: []int{}, Services: []ServiceRecord{}, Note: fmt.Sprintf("%q is not an IP address; resolve host names first", raw)}
	}
	addr := ip.String()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return HostResult{IP: addr, Ports: []int{}, Services: []ServiceRecord{}, Note: "private or reserved address: internet scan databases have no data for it"}
	}
	type answer struct {
		src   string
		h     HostResult
		stale bool
		err   error
	}
	var answers []answer
	var statuses []SourceStatus
	for _, src := range []string{SourceShodan, SourceCensys} {
		if ok, why := cfg.usable(src); !ok {
			statuses = append(statuses, SourceStatus{Source: src, Status: "skipped", Detail: why})
			continue
		}
		a := answer{src: src}
		switch src {
		case SourceShodan:
			a.h, a.stale, a.err = s.shodanHost(ctx, cfg, addr)
		case SourceCensys:
			a.h, a.stale, a.err = s.censysHost(ctx, cfg, addr)
		}
		answers = append(answers, a)
		statuses = append(statuses, statusOf(src, a.stale, a.err, len(a.h.Services)))
	}
	res := HostResult{IP: addr}
	for _, a := range answers {
		if a.err == nil {
			mergeHost(&res, a.h)
		}
	}
	res.Sources = statuses
	res.Complete = complete(statuses)
	if res.Ports == nil {
		res.Ports = []int{}
	}
	if res.Services == nil {
		res.Services = []ServiceRecord{}
	}
	if len(answers) == 0 {
		res.Note = "no scan database is configured: add a Shodan or Censys key under System → Settings → Recon sources"
	}
	return res
}

// mergeHost folds one source's answer into the merged result; services merge by port/transport.
func mergeHost(dst *HostResult, src HostResult) {
	dst.Hostnames = uniqSorted(append(dst.Hostnames, src.Hostnames...))
	dst.Org = firstNonEmpty(dst.Org, src.Org)
	dst.ASN = firstNonEmpty(dst.ASN, src.ASN)
	dst.OS = firstNonEmpty(dst.OS, src.OS)
	dst.Country = firstNonEmpty(dst.Country, src.Country)
	dst.City = firstNonEmpty(dst.City, src.City)
	dst.Vulns = uniqSorted(append(dst.Vulns, src.Vulns...))
	dst.Tags = uniqSorted(append(dst.Tags, src.Tags...))
	if src.LastSeen > dst.LastSeen {
		dst.LastSeen = src.LastSeen
	}
	for _, sv := range src.Services {
		merged := false
		for i := range dst.Services {
			d := &dst.Services[i]
			if d.Port != sv.Port || !sameTransport(d.Transport, sv.Transport) {
				continue
			}
			d.Transport = firstNonEmpty(d.Transport, sv.Transport)
			d.Protocol = firstNonEmpty(d.Protocol, sv.Protocol)
			d.Product = firstNonEmpty(d.Product, sv.Product)
			d.Version = firstNonEmpty(d.Version, sv.Version)
			d.CPE = uniqSorted(append(d.CPE, sv.CPE...))
			d.HTTPTitle = firstNonEmpty(d.HTTPTitle, sv.HTTPTitle)
			d.HTTPServer = firstNonEmpty(d.HTTPServer, sv.HTTPServer)
			d.TLSSubject = firstNonEmpty(d.TLSSubject, sv.TLSSubject)
			d.Hostnames = uniqSorted(append(d.Hostnames, sv.Hostnames...))
			d.Banner = firstNonEmpty(d.Banner, sv.Banner)
			if sv.LastSeen > d.LastSeen {
				d.LastSeen = sv.LastSeen
			}
			d.Sources = uniqSorted(append(d.Sources, sv.Sources...))
			merged = true
			break
		}
		if !merged {
			dst.Services = append(dst.Services, sv)
		}
	}
	sort.SliceStable(dst.Services, func(i, j int) bool { return dst.Services[i].Port < dst.Services[j].Port })
	ports := map[int]bool{}
	for _, p := range append(append([]int{}, dst.Ports...), src.Ports...) {
		ports[p] = true
	}
	for _, sv := range dst.Services {
		ports[sv.Port] = true
	}
	dst.Ports = dst.Ports[:0]
	for p := range ports {
		dst.Ports = append(dst.Ports, p)
	}
	sort.Ints(dst.Ports)
}

func sameTransport(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return a == "" || b == "" || a == b
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func firstNonEmptyList(lists ...[]string) []string {
	for _, l := range lists {
		if len(l) > 0 {
			return l
		}
	}
	return nil
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && cut < len(s) && s[cut]&0xC0 == 0x80 { // keep UTF-8 intact
		cut--
	}
	return s[:cut] + "…"
}
