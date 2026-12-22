package recon

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Censys Platform API. Free accounts may only use the lookup endpoints (one
// credit per host lookup, 100 credits a month); paid accounts send their
// organization id. The legacy Search v2 API is retired and not supported.
const censysBase = "https://api.platform.censys.io"

// censysCreds splits the stored credential "PAT" or "PAT:organization-id".
func censysCreds(raw string) (token, org string) {
	raw = strings.TrimSpace(raw)
	if i := strings.LastIndex(raw, ":"); i > 0 {
		return strings.TrimSpace(raw[:i]), strings.TrimSpace(raw[i+1:])
	}
	return raw, ""
}

func (s *Service) censysGet(ctx context.Context, cfg Settings, path, accept string, out any) error {
	// Free and Starter accounts may run one request at a time; more returns 429.
	if err := s.gate(SourceCensys).wait(ctx, time.Second); err != nil {
		return err
	}
	token, org := censysCreds(cfg.key(SourceCensys))
	h := map[string]string{"Authorization": "Bearer " + token, "Accept": accept + ", application/json"}
	if org != "" {
		h["X-Organization-ID"] = org
	}
	return s.doJSON(ctx, cfg.Proxy, http.MethodGet, s.base(SourceCensys, censysBase)+path, h, nil, out)
}

type censysAttr struct {
	Vendor  string `json:"vendor"`
	Product string `json:"product"`
	Version string `json:"version"`
	CPE     string `json:"cpe"`
}

type censysHostResp struct {
	Result struct {
		Resource struct {
			IP       string `json:"ip"`
			Location struct {
				City    string `json:"city"`
				Country string `json:"country"`
			} `json:"location"`
			AS struct {
				ASN  int    `json:"asn"`
				Name string `json:"name"`
			} `json:"autonomous_system"`
			Whois struct {
				Organization struct {
					Name string `json:"name"`
				} `json:"organization"`
			} `json:"whois"`
			DNS struct {
				Names []string `json:"names"`
			} `json:"dns"`
			OS       *censysAttr `json:"operating_system"`
			Services []struct {
				Port      int          `json:"port"`
				Transport string       `json:"transport_protocol"`
				Protocol  string       `json:"protocol"`
				Software  []censysAttr `json:"software"`
				Vulns     []struct {
					ID string `json:"id"`
				} `json:"vulns"`
				Banner    string `json:"banner"`
				ScanTime  string `json:"scan_time"`
				Endpoints []struct {
					Hostname string `json:"hostname"`
					HTTP     *struct {
						HTMLTitle string `json:"html_title"`
					} `json:"http"`
				} `json:"endpoints"`
			} `json:"services"`
		} `json:"resource"`
	} `json:"result"`
}

// censysHost returns Censys' view of an IP (1 credit per uncached lookup).
func (s *Service) censysHost(ctx context.Context, cfg Settings, ip string) (HostResult, bool, error) {
	return cached(ctx, s, "censys_host", ip, answerTTL, func() (HostResult, error) {
		var r censysHostResp
		if err := s.censysGet(ctx, cfg, "/v3/global/asset/host/"+url.PathEscape(ip), "application/vnd.censys.api.v3.host.v1+json", &r); err != nil {
			return HostResult{}, err
		}
		res := r.Result.Resource
		h := HostResult{IP: ip, Hostnames: uniqSorted(res.DNS.Names), Org: firstNonEmpty(res.Whois.Organization.Name, res.AS.Name),
			Country: res.Location.Country, City: res.Location.City}
		if res.AS.ASN > 0 {
			h.ASN = fmt.Sprintf("AS%d", res.AS.ASN)
		}
		if res.OS != nil {
			h.OS = strings.TrimSpace(res.OS.Product + " " + res.OS.Version)
		}
		for _, sv := range res.Services {
			rec := ServiceRecord{Port: sv.Port, Transport: strings.ToLower(sv.Transport), Protocol: strings.ToLower(sv.Protocol),
				Banner: clip(sv.Banner, maxBanner), LastSeen: sv.ScanTime, Sources: []string{SourceCensys}}
			for _, sw := range sv.Software {
				if rec.Product == "" && sw.Product != "" {
					rec.Product, rec.Version = sw.Product, sw.Version
				}
				if sw.CPE != "" {
					rec.CPE = append(rec.CPE, sw.CPE)
				}
			}
			for _, ep := range sv.Endpoints {
				if ep.Hostname != "" {
					rec.Hostnames = append(rec.Hostnames, ep.Hostname)
				}
				if ep.HTTP != nil && rec.HTTPTitle == "" {
					rec.HTTPTitle = clip(ep.HTTP.HTMLTitle, 200)
				}
			}
			rec.Hostnames = uniqSorted(rec.Hostnames)
			for _, v := range sv.Vulns {
				h.Vulns = append(h.Vulns, v.ID)
			}
			h.Services = append(h.Services, rec)
		}
		h.Vulns = uniqSorted(h.Vulns)
		return h, nil
	})
}

// censysTest checks the token with the free credit balance call.
func (s *Service) censysTest(ctx context.Context, cfg Settings) (string, error) {
	var r struct {
		Result struct {
			Balance int `json:"balance"`
		} `json:"result"`
	}
	_, org := censysCreds(cfg.key(SourceCensys))
	path := "/v3/accounts/users/credits"
	if org != "" {
		path = "/v3/accounts/organizations/" + url.PathEscape(org) + "/credits"
	}
	if err := s.censysGet(ctx, cfg, path, "application/json", &r); err != nil {
		return "", err
	}
	return fmt.Sprintf("%d credits left", r.Result.Balance), nil
}
