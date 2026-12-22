package knowledge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// BatchSize is how many texts one embeddings request carries.
const BatchSize = 32

// EmbedConfig points at an OpenAI-compatible embeddings endpoint (OpenAI,
// Ollama, vLLM, LiteLLM, LM Studio …). BaseURL ends before /embeddings, e.g.
// https://api.openai.com/v1 or http://ollama:11434/v1.
type EmbedConfig struct {
	BaseURL string
	Model   string
	Key     string
}

// Usable reports whether semantic search is configured.
func (c EmbedConfig) Usable() bool {
	return strings.TrimSpace(c.BaseURL) != "" && strings.TrimSpace(c.Model) != ""
}

// ValidateBaseURL accepts an http(s) URL without credentials or query.
func ValidateBaseURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" {
		return fmt.Errorf("base URL must look like https://api.openai.com/v1 or http://ollama:11434/v1")
	}
	return nil
}

var embedClient = &http.Client{
	Timeout:   2 * time.Minute,
	Transport: &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 4, IdleConnTimeout: 90 * time.Second},
}

// Embed returns one normalised vector per text, in order.
func Embed(ctx context.Context, cfg EmbedConfig, texts []string) ([][]float32, error) {
	if !cfg.Usable() {
		return nil, fmt.Errorf("no embedding model configured")
	}
	body, _ := json.Marshal(map[string]any{"model": strings.TrimSpace(cfg.Model), "input": texts})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if k := strings.TrimSpace(cfg.Key); k != "" {
		req.Header.Set("Authorization", "Bearer "+k)
	}
	resp, err := embedClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return nil, fmt.Errorf("embeddings endpoint: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var r struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<20)).Decode(&r); err != nil {
		return nil, fmt.Errorf("embeddings endpoint: %w", err)
	}
	if len(r.Data) != len(texts) {
		return nil, fmt.Errorf("embeddings endpoint returned %d vectors for %d texts", len(r.Data), len(texts))
	}
	sort.SliceStable(r.Data, func(i, j int) bool { return r.Data[i].Index < r.Data[j].Index })
	out := make([][]float32, len(texts))
	dim := len(r.Data[0].Embedding)
	for i, d := range r.Data {
		if len(d.Embedding) == 0 || len(d.Embedding) != dim {
			return nil, fmt.Errorf("embeddings endpoint returned vectors of different length")
		}
		out[i] = Normalize(d.Embedding)
	}
	return out, nil
}

// Normalize scales v to unit length, so a dot product is the cosine similarity.
func Normalize(v []float32) []float32 {
	var sum float64
	for _, f := range v {
		sum += float64(f) * float64(f)
	}
	if sum == 0 {
		return v
	}
	n := float32(1 / math.Sqrt(sum))
	out := make([]float32, len(v))
	for i, f := range v {
		out[i] = f * n
	}
	return out
}

// Dot is the dot product; for normalised vectors of equal length it is the cosine similarity.
func Dot(a, b []float32) float32 {
	if len(a) != len(b) {
		return -2 // incomparable: ranks below every real match
	}
	var s float32
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

// EmbedText is what gets embedded for a chunk: the document title and heading path give it context.
func EmbedText(title, heading, content string) string {
	var b strings.Builder
	b.WriteString(title)
	if heading != "" {
		b.WriteString(" › " + heading)
	}
	b.WriteString("\n\n" + content)
	return b.String()
}
