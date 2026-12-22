//go:build ignore

package knowledge

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSplitKeepsHeadingPath(t *testing.T) {
	doc := "Intro line.\n\n# Web\n\nGeneral web notes.\n\n## SQL injection\n\nUse time-based probes.\n\n### Oracle\n\nDBMS_PIPE.RECEIVE_MESSAGE\n\n## XSS\n\nContext first.\n\n# Network\n\nSMB signing.\n"
	got := Split(doc)
	want := []Piece{
		{"", "Intro line."},
		{"Web", "General web notes."},
		{"Web › SQL injection", "Use time-based probes."},
		{"Web › SQL injection › Oracle", "DBMS_PIPE.RECEIVE_MESSAGE"},
		{"Web › XSS", "Context first."},
		{"Network", "SMB signing."},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d pieces: %+v", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("piece %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestSplitKeepsCodeFencesWhole(t *testing.T) {
	doc := "# Payloads\n\n```sql\n' OR 1=1 --\n\n# not a heading inside a fence\n\nUNION SELECT 1\n```\n\nAfter.\n"
	got := Split(doc)
	if len(got) != 1 || !strings.Contains(got[0].Content, "# not a heading") || !strings.Contains(got[0].Content, "After.") || got[0].Heading != "Payloads" {
		t.Fatalf("fence split or heading taken from inside a fence: %+v", got)
	}
}

func TestSplitPacksAndCutsLongText(t *testing.T) {
	para := strings.Repeat("word ", 100) // 500 chars
	doc := strings.Repeat(para+"\n\n", 10)
	got := Split(doc)
	if len(got) < 3 {
		t.Fatalf("10 paragraphs of 500 chars should span several chunks, got %d", len(got))
	}
	for _, p := range got {
		if n := utf8.RuneCountInString(p.Content); n > MaxChars {
			t.Errorf("chunk of %d chars exceeds %d", n, MaxChars)
		}
	}
	huge := strings.Repeat("ä", 5000) // no break points at all
	parts := Split(huge)
	total := 0
	for _, p := range parts {
		n := utf8.RuneCountInString(p.Content)
		if n > MaxChars {
			t.Errorf("hard cut chunk of %d chars", n)
		}
		total += n
	}
	if total != 5000 {
		t.Errorf("hard cut lost text: %d of 5000 chars", total)
	}
	if len(Split("  \n\n \r\n")) != 0 {
		t.Error("blank input must give no chunks")
	}
}

func TestFuse(t *testing.T) {
	got := Fuse([]int64{1, 2, 3}, []int64{3, 4, 1})
	// 1 and 3 appear in both lists and lead; 1 ranks first in the first list.
	if len(got) != 4 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("fused order %v", got)
	}
	if len(Fuse()) != 0 || len(Fuse(nil, nil)) != 0 {
		t.Error("empty input must fuse to nothing")
	}
}

func TestIndexNearest(t *testing.T) {
	var x Index
	if x.Valid("m", 1) {
		t.Fatal("an unloaded index is not valid")
	}
	x.Load("m", 1, []Vector{
		{1, Normalize([]float32{1, 0, 0})},
		{2, Normalize([]float32{0.9, 0.1, 0})},
		{3, Normalize([]float32{0, 1, 0})},
		{4, Normalize([]float32{1, 0})}, // other dimension: never matches
	})
	if !x.Valid("m", 1) || x.Valid("m", 2) || x.Valid("other", 1) || x.Len() != 4 {
		t.Fatal("validity tracking")
	}
	got := x.Nearest(Normalize([]float32{1, 0.05, 0}), 10)
	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Errorf("nearest %v (orthogonal and mismatched vectors must be dropped)", got)
	}
	if got := x.Nearest(Normalize([]float32{1, 0, 0}), 1); len(got) != 1 {
		t.Errorf("k not applied: %v", got)
	}
}

func TestEmbedClient(t *testing.T) {
	var auth, path string
	var body struct {
		Model string   `json:"model"`
		Input []string `json:"input"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, path = r.Header.Get("Authorization"), r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&body)
		// Answer out of order: the client must sort by index.
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{
			{"index": 1, "embedding": []float32{0, 3}},
			{"index": 0, "embedding": []float32{3, 4}},
		}})
	}))
	defer srv.Close()
	cfg := EmbedConfig{BaseURL: srv.URL + "/v1/", Model: " nomic-embed-text ", Key: "k1"}
	vecs, err := Embed(context.Background(), cfg, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer k1" || path != "/v1/embeddings" || body.Model != "nomic-embed-text" || len(body.Input) != 2 {
		t.Errorf("request auth=%q path=%q body=%+v", auth, path, body)
	}
	if math.Abs(float64(vecs[0][0])-0.6) > 1e-6 || math.Abs(float64(vecs[1][1])-1) > 1e-6 {
		t.Errorf("vectors not normalised in input order: %v", vecs)
	}
	if _, err := Embed(context.Background(), cfg, []string{"a", "b", "c"}); err == nil {
		t.Error("a vector count mismatch must fail")
	}
	if _, err := Embed(context.Background(), EmbedConfig{}, []string{"a"}); err == nil {
		t.Error("an unconfigured endpoint must fail")
	}
	noKey := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("no Authorization header without a key")
		}
		http.Error(w, `{"error":"model not found"}`, 404)
	}))
	defer noKey.Close()
	if _, err := Embed(context.Background(), EmbedConfig{BaseURL: noKey.URL, Model: "x"}, []string{"a"}); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("error %v", err)
	}
}

func TestValidateBaseURL(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://api.openai.com/v1": true,
		"http://ollama:11434/v1":    true,
		"ollama:11434":              false,
		"http://u:p@host/v1":        false,
		"https://host/v1?x=1":       false,
	} {
		if err := ValidateBaseURL(raw); (err == nil) != ok {
			t.Errorf("%q: %v", raw, err)
		}
	}
}
