//go:build ignore

package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/db"
)

func knowledgeTestServer(t *testing.T) *Server {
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
	cleanup := func() {
		for _, k := range []string{settingKnowledgeBaseURL, settingKnowledgeModel, settingKnowledgeKey, knowledgeSeedFlag} {
			_, _ = pg.Exec(`DELETE FROM settings WHERE key=$1`, k)
		}
		_, _ = pg.Exec(`DELETE FROM knowledge_docs WHERE title LIKE 'zzkbs %'`)
		_, _ = pg.Exec(`DELETE FROM tools WHERE key IN ('knowledge_search','knowledge_read')`)
	}
	cleanup()
	t.Cleanup(cleanup)
	return &Server{m: &Manager{pg: pg, dir: t.TempDir()}}
}

// fakeEmbedder maps texts to 2-d vectors: anything about "cats" points one way,
// everything else the other, so semantic matches are predictable.
func fakeEmbedder(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Input []string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		data := []map[string]any{}
		for i, s := range in.Input {
			v := []float32{0, 1}
			if strings.Contains(strings.ToLower(s), "cat") || strings.Contains(strings.ToLower(s), "feline") {
				v = []float32{1, 0}
			}
			data = append(data, map[string]any{"index": i, "embedding": v})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func postKnowledgeDoc(t *testing.T, s *Server, body string) (int, map[string]any) {
	t.Helper()
	w := httptest.NewRecorder()
	s.createKnowledgeDoc(w, httptest.NewRequest("POST", "/api/knowledge/docs", strings.NewReader(body)))
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func TestKnowledgeHybridSearch(t *testing.T) {
	s := knowledgeTestServer(t)
	if code, out := postKnowledgeDoc(t, s, `{"title":"zzkbs pets","tags":["Notes"],"content":"# Cats\n\nCats sleep a lot.\n\n# Dogs\n\nzzkbsdog dogs bark."}`); code != 201 || out["chunks"].(float64) != 2 {
		t.Fatalf("create: %d %v", code, out)
	}
	if code, _ := postKnowledgeDoc(t, s, `{"title":" ","content":"x"}`); code != 400 {
		t.Errorf("empty title accepted: %d", code)
	}

	// Keyword only while no embedding model is configured.
	res, err := s.knowledgeSearch(context.Background(), "zzkbsdog", nil, 5)
	if err != nil || res.Mode != "keyword" || len(res.Hits) != 1 || res.Hits[0].Heading != "Dogs" || res.Hits[0].Match != "keyword" {
		t.Fatalf("keyword search %+v %v", res, err)
	}

	emb := fakeEmbedder(t)
	for k, v := range map[string]string{settingKnowledgeBaseURL: emb.URL, settingKnowledgeModel: "fake"} {
		if err := s.m.pg.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	// Before the embedder ran, search is hybrid but says vectors are missing.
	res, _ = s.knowledgeSearch(context.Background(), "feline behaviour", nil, 5)
	if res.Mode != "hybrid" || !strings.Contains(res.Note, "not embedded yet") {
		t.Errorf("before embedding: %+v", res)
	}
	s.embedPendingChunks(context.Background())
	knowledgeVersion.Add(1)
	res, _ = s.knowledgeSearch(context.Background(), "feline behaviour", []string{"notes"}, 5)
	if len(res.Hits) == 0 || res.Hits[0].Heading != "Cats" || res.Hits[0].Match != "semantic" {
		t.Fatalf("semantic hit expected first: %+v", res)
	}
	// An unreachable endpoint degrades to keyword search with a note.
	_ = s.m.pg.SetSetting(settingKnowledgeBaseURL, "http://127.0.0.1:1")
	res, _ = s.knowledgeSearch(context.Background(), "zzkbsdog", nil, 5)
	if res.Mode != "keyword" || !strings.Contains(res.Note, "semantic search unavailable") || len(res.Hits) != 1 {
		t.Errorf("degraded search %+v", res)
	}
}

func TestSeedKnowledgeTools(t *testing.T) {
	s := knowledgeTestServer(t)
	s.seedKnowledgeTools()
	for _, name := range []string{"knowledge_search", "knowledge_read"} {
		tool, _ := s.m.pg.GetTool(name)
		if tool == nil || !contains(tool.Agents, "worker") || !contains(tool.Agents, researcherAgentKey) {
			t.Errorf("%s bindings %v", name, tool)
		}
	}
}
