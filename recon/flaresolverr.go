package recon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Fetch limits.
const (
	DefaultFetchBody = 30000
	MaxFetchBody     = 200000
	defaultSolveSecs = 60
	maxSolveSecs     = 180
)

// FetchRequest asks FlareSolverr to load one page.
type FetchRequest struct {
	URL      string `json:"url"`
	Method   string `json:"method,omitempty"`    // GET (default) | POST
	PostData string `json:"post_data,omitempty"` // application/x-www-form-urlencoded body for POST
	MaxBody  int    `json:"max_body,omitempty"`  // characters of HTML to return
	Timeout  int    `json:"timeout,omitempty"`   // seconds for solving the challenge
}

// Cookie is one browser cookie after the challenge was solved.
type Cookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain,omitempty"`
	Path     string  `json:"path,omitempty"`
	Expires  float64 `json:"expires,omitempty"`
	HTTPOnly bool    `json:"httpOnly,omitempty"`
	Secure   bool    `json:"secure,omitempty"`
}

// FetchResult is the page as the browser saw it, plus what is needed to keep
// talking to the site with a normal HTTP client (cookies and user agent).
// FlareSolverr reports neither the real status code nor response headers.
type FetchResult struct {
	URL          string   `json:"url"`
	FinalURL     string   `json:"final_url,omitempty"`
	UserAgent    string   `json:"user_agent,omitempty"`
	Cookies      []Cookie `json:"cookies"`
	CookieHeader string   `json:"cookie_header,omitempty"`
	Body         string   `json:"body"`
	BodyChars    int      `json:"body_chars"`
	Truncated    bool     `json:"truncated,omitempty"`
	Message      string   `json:"message,omitempty"` // e.g. "Challenge solved!" / "Challenge not detected!"
	ElapsedMS    int64    `json:"elapsed_ms"`
}

type fsProxy struct {
	URL      string `json:"url"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

type fsRequest struct {
	Cmd        string   `json:"cmd"`
	Session    string   `json:"session,omitempty"`
	URL        string   `json:"url,omitempty"`
	PostData   string   `json:"postData,omitempty"`
	MaxTimeout int      `json:"maxTimeout,omitempty"`
	Proxy      *fsProxy `json:"proxy,omitempty"`
}

type fsResponse struct {
	Status   string `json:"status"`
	Message  string `json:"message"`
	Solution struct {
		URL       string          `json:"url"`
		Response  json.RawMessage `json:"response"`
		Cookies   []Cookie        `json:"cookies"`
		UserAgent string          `json:"userAgent"`
	} `json:"solution"`
	Session string `json:"session"`
	Version string `json:"version"`
}

// fsProxyFrom turns a proxy URL into FlareSolverr's form, which takes the
// credentials apart from the URL. An empty or unparsable URL means no proxy.
func fsProxyFrom(raw string) *fsProxy {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil
	}
	p := &fsProxy{}
	if u.User != nil {
		p.Username = u.User.Username()
		p.Password, _ = u.User.Password()
	}
	p.URL = u.Scheme + "://" + u.Host
	return p
}

func (s *Service) flareSolverrBase(cfg Settings) string {
	return s.base(SourceFlareSolverr, strings.TrimRight(cfg.key(SourceFlareSolverr), "/"))
}

// Fetch loads a page through FlareSolverr. The caller checks scope first: the
// request goes straight to the target from FlareSolverr's browser (through the
// target proxy when one is set) and is not recorded by the traffic proxy.
func (s *Service) Fetch(ctx context.Context, req FetchRequest) (FetchResult, error) {
	cfg := s.settings()
	res := FetchResult{URL: req.URL, Cookies: []Cookie{}}
	if ok, why := cfg.usable(SourceFlareSolverr); !ok {
		return res, fmt.Errorf("FlareSolverr is not available: %s (System → Settings → Recon sources)", why)
	}
	u, err := url.Parse(strings.TrimSpace(req.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return res, fmt.Errorf("url must be an absolute http(s) URL")
	}
	cmd := "request.get"
	switch strings.ToUpper(strings.TrimSpace(req.Method)) {
	case "", http.MethodGet:
		if req.PostData != "" {
			return res, fmt.Errorf("post_data needs method POST")
		}
	case http.MethodPost:
		cmd = "request.post"
	default:
		return res, fmt.Errorf("method must be GET or POST")
	}
	secs := req.Timeout
	if secs <= 0 {
		secs = defaultSolveSecs
	}
	if secs > maxSolveSecs {
		secs = maxSolveSecs
	}
	maxBody := req.MaxBody
	if maxBody <= 0 {
		maxBody = DefaultFetchBody
	}
	if maxBody > MaxFetchBody {
		maxBody = MaxFetchBody
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(secs+30)*time.Second)
	defer cancel()
	start := time.Now()
	fr := fsRequest{Cmd: cmd, URL: u.String(), PostData: req.PostData, MaxTimeout: secs * 1000}
	if p := fsProxyFrom(cfg.TargetProxy); p != nil {
		if p.Username == "" && p.Password == "" {
			fr.Proxy = p
		} else {
			// One-off requests take no proxy credentials; a session does.
			sess, err := s.flareSolverr(ctx, cfg, fsRequest{Cmd: "sessions.create", Proxy: p})
			if err != nil {
				return res, err
			}
			fr.Session = sess.Session
			defer func() {
				dctx, dcancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
				defer dcancel()
				_, _ = s.flareSolverr(dctx, cfg, fsRequest{Cmd: "sessions.destroy", Session: sess.Session})
			}()
		}
	}
	r, err := s.flareSolverr(ctx, cfg, fr)
	res.ElapsedMS = time.Since(start).Milliseconds()
	if err != nil {
		return res, err
	}
	sol := r.Solution
	res.FinalURL, res.UserAgent, res.Message = sol.URL, sol.UserAgent, r.Message
	if sol.Cookies != nil {
		res.Cookies = sol.Cookies
	}
	parts := make([]string, 0, len(res.Cookies))
	for _, c := range res.Cookies {
		parts = append(parts, c.Name+"="+c.Value)
	}
	res.CookieHeader = strings.Join(parts, "; ")
	var html string
	if json.Unmarshal(sol.Response, &html) != nil {
		html = string(sol.Response) // JSON documents come back as objects
	}
	res.BodyChars = len([]rune(html))
	if res.BodyChars > maxBody {
		html = string([]rune(html)[:maxBody])
		res.Truncated = true
	}
	res.Body = html
	return res, nil
}

// flareSolverr sends one command; FlareSolverr answers failures with HTTP 500 and a JSON message.
func (s *Service) flareSolverr(ctx context.Context, cfg Settings, req fsRequest) (fsResponse, error) {
	body, _ := json.Marshal(req)
	var r fsResponse
	err := s.doJSON(ctx, "", http.MethodPost, s.flareSolverrBase(cfg)+"/v1", nil, bytes.NewReader(body), &r)
	if err != nil {
		if he, ok := err.(*httpError); ok {
			var fr fsResponse
			if json.Unmarshal([]byte(he.body), &fr) == nil && fr.Message != "" {
				return r, fmt.Errorf("FlareSolverr: %s", fr.Message)
			}
		}
		return r, fmt.Errorf("FlareSolverr: %w", err)
	}
	if r.Status != "ok" {
		return r, fmt.Errorf("FlareSolverr: %s", firstNonEmpty(r.Message, r.Status))
	}
	return r, nil
}

// flareSolverrTest asks the service whether it is up.
func (s *Service) flareSolverrTest(ctx context.Context, cfg Settings) (string, error) {
	var r struct {
		Msg       string `json:"msg"`
		Version   string `json:"version"`
		UserAgent string `json:"userAgent"`
	}
	if err := s.doJSON(ctx, "", http.MethodGet, s.flareSolverrBase(cfg)+"/", nil, nil, &r); err != nil {
		return "", err
	}
	if r.Version == "" && r.Msg == "" {
		return "", fmt.Errorf("the URL answers, but not like FlareSolverr")
	}
	return strings.TrimSpace(fmt.Sprintf("%s version %s", r.Msg, r.Version)), nil
}
