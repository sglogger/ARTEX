package recon

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const shodanBase = "https://api.shodan.io"

type shodanDomainResp struct {
	Domain     string   `json:"domain"`
	Subdomains []string `json:"subdomains"`
	Data       []struct {
		Subdomain string `json:"subdomain"`
		Type      string `json:"type"`
		Value     string `json:"value"`
		LastSeen  string `json:"last_seen"`
	} `json:"data"`
	More bool `json:"more"`
}

// shodanDomainAnswer is the cached form of a Shodan DNS answer.
type shodanDomainAnswer struct {
	Names   []string    `json:"names"`
	Records []DNSRecord `json:"records"`
	More    bool        `json:"more"`
}

func (s *Service) shodanGet(ctx context.Context, cfg Settings, path string, q url.Values, out any) error {
	if err := s.gate(SourceShodan).wait(ctx, time.Second); err != nil { // API limit: 1 request/s
		return err
	}
	if q == nil {
		q = url.Values{}
	}
	q.Set("key", cfg.key(SourceShodan))
	return s.doJSON(ctx, cfg.Proxy, http.MethodGet, s.base(SourceShodan, shodanBase)+path+"?"+q.Encode(), nil, nil, out)
}

// shodanDomain returns the names and DNS records Shodan knows under domain (first page, 1 query credit).
func (s *Service) shodanDomain(ctx context.Context, cfg Settings, domain string) (shodanDomainAnswer, bool, error) {
	return cached(ctx, s, "shodan_dns", domain, answerTTL, func() (shodanDomainAnswer, error) {
		var r shodanDomainResp
		if err := s.shodanGet(ctx, cfg, "/dns/domain/"+url.PathEscape(domain), nil, &r); err != nil {
			if he, ok := err.(*httpError); ok && (he.status == 401 || he.status == 403) {
				return shodanDomainAnswer{}, fmt.Errorf("%w (domain lookups need a Shodan membership or paid API plan)", err)
			}
			return shodanDomainAnswer{}, err
		}
		a := shodanDomainAnswer{More: r.More}
		full := func(sub string) string {
			if sub == "" {
				return domain
			}
			return sub + "." + domain
		}
		for _, sub := range r.Subdomains {
			a.Names = append(a.Names, full(sub))
		}
		for _, d := range r.Data {
			a.Names = append(a.Names, full(d.Subdomain))
			a.Records = append(a.Records, DNSRecord{Name: full(d.Subdomain), Type: d.Type, Value: d.Value, LastSeen: d.LastSeen})
		}
		a.Names = uniqSorted(a.Names)
		return a, nil
	})
}

type shodanHostResp struct {
	IPStr       string   `json:"ip_str"`
	Hostnames   []string `json:"hostnames"`
	Domains     []string `json:"domains"`
	Org         string   `json:"org"`
	ISP         string   `json:"isp"`
	ASN         string   `json:"asn"`
	OS          string   `json:"os"`
	CountryName string   `json:"country_name"`
	City        string   `json:"city"`
	Ports       []int    `json:"ports"`
	Vulns       []string `json:"vulns"`
	Tags        []string `json:"tags"`
	LastUpdate  string   `json:"last_update"`
	Data        []struct {
		Port      int      `json:"port"`
		Transport string   `json:"transport"`
		Product   string   `json:"product"`
		Version   string   `json:"version"`
		CPE23     []string `json:"cpe23"`
		CPE       []string `json:"cpe"`
		Data      string   `json:"data"`
		Timestamp string   `json:"timestamp"`
		Hostnames []string `json:"hostnames"`
		Shodan    struct {
			Module string `json:"module"`
		} `json:"_shodan"`
		HTTP *struct {
			Title  string `json:"title"`
			Server string `json:"server"`
			Host   string `json:"host"`
		} `json:"http"`
		SSL *struct {
			Cert struct {
				Subject map[string]string `json:"subject"`
			} `json:"cert"`
		} `json:"ssl"`
	} `json:"data"`
}

// shodanHost returns Shodan's last view of an IP (free: host lookups cost no credits).
func (s *Service) shodanHost(ctx context.Context, cfg Settings, ip string) (HostResult, bool, error) {
	return cached(ctx, s, "shodan_host", ip, answerTTL, func() (HostResult, error) {
		var r shodanHostResp
		if err := s.shodanGet(ctx, cfg, "/shodan/host/"+url.PathEscape(ip), nil, &r); err != nil {
			return HostResult{}, err
		}
		h := HostResult{
			IP: ip, Hostnames: uniqSorted(append(r.Hostnames, r.Domains...)), Org: firstNonEmpty(r.Org, r.ISP), ASN: r.ASN, OS: r.OS,
			Country: r.CountryName, City: r.City, Ports: r.Ports, Vulns: r.Vulns, Tags: r.Tags, LastSeen: r.LastUpdate,
		}
		for _, d := range r.Data {
			svc := ServiceRecord{
				Port: d.Port, Transport: d.Transport, Protocol: d.Shodan.Module, Product: d.Product, Version: d.Version,
				CPE: firstNonEmptyList(d.CPE23, d.CPE), Banner: clip(d.Data, maxBanner), Hostnames: d.Hostnames, LastSeen: d.Timestamp,
				Sources: []string{SourceShodan},
			}
			if d.HTTP != nil {
				svc.HTTPTitle, svc.HTTPServer = clip(d.HTTP.Title, 200), d.HTTP.Server
			}
			if d.SSL != nil {
				svc.TLSSubject = d.SSL.Cert.Subject["CN"]
			}
			h.Services = append(h.Services, svc)
		}
		return h, nil
	})
}

// shodanTest checks the key with the free /api-info call.
func (s *Service) shodanTest(ctx context.Context, cfg Settings) (string, error) {
	var r struct {
		Plan         string `json:"plan"`
		QueryCredits int    `json:"query_credits"`
		ScanCredits  int    `json:"scan_credits"`
	}
	if err := s.shodanGet(ctx, cfg, "/api-info", nil, &r); err != nil {
		return "", err
	}
	return fmt.Sprintf("plan %s, %d query credits left", strings.TrimSpace(r.Plan), r.QueryCredits), nil
}
