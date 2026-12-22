package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/knowledge"
	actool "github.com/Autumn-27/norma/tool"
)

const (
	settingKnowledgeBaseURL = "knowledge_embed_base_url"
	settingKnowledgeModel   = "knowledge_embed_model"
	settingKnowledgeKey     = "knowledge_embed_key"
	knowledgeSeedFlag       = "knowledge_tools_v1"
	maxKnowledgeBody        = db.MaxKnowledgeDocBytes + 64<<10
	knowledgeCandidates     = 50
)

var knowledgeAgents = []string{"mainagent", "planner", "worker", "pentest", "auto", researcherAgentKey}

var (
	knowledgeKick    = make(chan struct{}, 1)
	knowledgeVersion atomic.Uint64 // bumped whenever stored chunks or vectors change
	knowledgeIndex   knowledge.Index
	knowledgeLoadMu  sync.Mutex

	knowledgeStatusMu sync.Mutex
	knowledgeStatus   struct {
		Running   bool      `json:"running"`
		LastError string    `json:"last_error,omitempty"`
		LastRun   time.Time `json:"last_run,omitempty"`
	}
)

// knowledgeEmbedConfig reads the embedding endpoint; empty base URL or model = keyword search only.
func (s *Server) knowledgeEmbedConfig() knowledge.EmbedConfig {
	get := func(k string) string { v, _, _ := s.m.pg.GetSetting(k); return strings.TrimSpace(v) }
	return knowledge.EmbedConfig{BaseURL: get(settingKnowledgeBaseURL), Model: get(settingKnowledgeModel), Key: get(settingKnowledgeKey)}
}

// embedModelID names the vector space: the same model name on another endpoint may differ.
func embedModelID(cfg knowledge.EmbedConfig) string {
	host := ""
	if u, err := url.Parse(strings.TrimSpace(cfg.BaseURL)); err == nil {
		host = u.Host
	}
	return strings.TrimSpace(cfg.Model) + "@" + host
}

func kickKnowledgeEmbedder() {
	knowledgeVersion.Add(1)
	select {
	case knowledgeKick <- struct{}{}:
	default:
	}
}

// runKnowledgeEmbedder fills in missing vectors whenever documents or the
// embedding settings change, and retries pending work every 10 minutes.
func (s *Server) runKnowledgeEmbedder(ctx context.Context) {
	tick := time.NewTicker(10 * time.Minute)
	defer tick.Stop()
	kickKnowledgeEmbedder()
	for {
		select {
		case <-ctx.Done():
			return
		case <-knowledgeKick:
		case <-tick.C:
		}
		s.embedPendingChunks(ctx)
	}
}

func setKnowledgeStatus(running bool, err error) {
	knowledgeStatusMu.Lock()
	defer knowledgeStatusMu.Unlock()
	knowledgeStatus.Running = running
	if !running {
		knowledgeStatus.LastRun = time.Now()
		knowledgeStatus.LastError = ""
		if err != nil {
			knowledgeStatus.LastError = err.Error()
		}
	}
}

func (s *Server) embedPendingChunks(ctx context.Context) {
	cfg := s.knowledgeEmbedConfig()
	if !cfg.Usable() {
		return
	}
	model := embedModelID(cfg)
	setKnowledgeStatus(true, nil)
	var runErr error
	defer func() { setKnowledgeStatus(false, runErr) }()
	for ctx.Err() == nil {
		chunks, err := s.m.pg.KnowledgeChunksToEmbed(model, knowledge.BatchSize)
		if err != nil || len(chunks) == 0 {
			runErr = err
			return
		}
		texts := make([]string, len(chunks))
		for i, c := range chunks {
			texts[i] = knowledge.EmbedText(c.Title, c.Heading, c.Content)
		}
		bctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		vecs, err := knowledge.Embed(bctx, cfg, texts)
		cancel()
		if err != nil {
			runErr = err
			log.Printf("[knowledge] embedding failed: %v", err)
			return
		}
		for i, c := range chunks {
			if err := s.m.pg.SetKnowledgeEmbedding(c.ID, model, vecs[i]); err != nil {
				runErr = err
				return
			}
		}
		knowledgeVersion.Add(1)
	}
}

// knowledgeVectors makes sure the in-memory index holds the current vectors of model.
func (s *Server) knowledgeVectors(model string) error {
	v := knowledgeVersion.Load()
	if knowledgeIndex.Valid(model, v) {
		return nil
	}
	knowledgeLoadMu.Lock()
	defer knowledgeLoadMu.Unlock()
	v = knowledgeVersion.Load()
	if knowledgeIndex.Valid(model, v) {
		return nil
	}
	rows, err := s.m.pg.KnowledgeVectors(model)
	if err != nil {
		return err
	}
	vecs := make([]knowledge.Vector, len(rows))
	for i, r := range rows {
		vecs[i] = knowledge.Vector{ChunkID: r.ChunkID, Vec: r.Vec}
	}
	knowledgeIndex.Load(model, v, vecs)
	return nil
}

type knowledgeHit struct {
	db.KnowledgeChunk
	Match string `json:"match"` // keyword | semantic | both
}

type knowledgeSearchResult struct {
	Query string         `json:"query"`
	Mode  string         `json:"mode"` // keyword | hybrid
	Hits  []knowledgeHit `json:"hits"`
	Note  string         `json:"note,omitempty"`
}

// knowledgeSearch runs keyword search and, when an embedding model is set,
// semantic search, and fuses both rankings.
func (s *Server) knowledgeSearch(ctx context.Context, query string, tags []string, limit int) (knowledgeSearchResult, error) {
	if limit <= 0 {
		limit = 6
	}
	limit = min(limit, 20)
	res := knowledgeSearchResult{Query: query, Mode: "keyword", Hits: []knowledgeHit{}}
	text, err := s.m.pg.SearchKnowledgeText(query, tags, knowledgeCandidates)
	if err != nil {
		return res, err
	}
	textIDs := make([]int64, len(text))
	kw := map[int64]bool{}
	for i, c := range text {
		textIDs[i] = c.ID
		kw[c.ID] = true
	}
	var semIDs []int64
	sem := map[int64]bool{}
	var notes []string
	if cfg := s.knowledgeEmbedConfig(); cfg.Usable() {
		model := embedModelID(cfg)
		ectx, cancel := context.WithTimeout(ctx, 30*time.Second)
		qv, eerr := knowledge.Embed(ectx, cfg, []string{query})
		cancel()
		switch {
		case eerr != nil:
			notes = append(notes, "semantic search unavailable ("+eerr.Error()+"); keyword results only")
		case s.knowledgeVectors(model) != nil:
			notes = append(notes, "semantic search unavailable (vectors could not be loaded); keyword results only")
		default:
			res.Mode = "hybrid"
			semIDs = knowledgeIndex.Nearest(qv[0], knowledgeCandidates)
			for _, id := range semIDs {
				sem[id] = true
			}
			if total, embedded, err := s.m.pg.KnowledgeEmbedCounts(model); err == nil && embedded < total {
				notes = append(notes, fmt.Sprintf("%d of %d chunks are not embedded yet and are found by keywords only", total-embedded, total))
			}
		}
	}
	ids := knowledge.Fuse(textIDs, semIDs)
	if len(ids) > 3*limit {
		ids = ids[:3*limit] // spare candidates for documents the tag/enabled filter drops
	}
	chunks, err := s.m.pg.KnowledgeChunksByID(ids, tags)
	if err != nil {
		return res, err
	}
	for _, c := range chunks {
		if len(res.Hits) == limit {
			break
		}
		m := "keyword"
		switch {
		case kw[c.ID] && sem[c.ID]:
			m = "both"
		case sem[c.ID]:
			m = "semantic"
		}
		res.Hits = append(res.Hits, knowledgeHit{KnowledgeChunk: c, Match: m})
	}
	if len(res.Hits) == 0 {
		notes = append(notes, "nothing found; try other words or fewer tags")
	}
	res.Note = strings.Join(notes, "; ")
	return res, nil
}

// ---- agent tools ----

func (s *Server) knowledgeTools() []actool.CoreTool {
	return []actool.CoreTool{s.toolKnowledgeSearch(), s.toolKnowledgeRead()}
}

func (s *Server) toolKnowledgeSearch() actool.CoreTool {
	return roTool("knowledge_search",
		"Search the team's knowledge base: methodology notes, checklists, playbooks, rules of engagement and lessons learned that users uploaded under System → Knowledge. "+
			"Use it before deciding how to test something specific (a product, a vulnerability class, a client's rules) and cite the document titles you rely on. "+
			"Keyword search always runs (supports \"phrases\", OR and -exclusions); when an embedding model is configured, semantic search is added and both rankings are fused. "+
			"Each hit is one section of a document; read the surrounding sections with knowledge_read.",
		objSchema(map[string]any{
			"query": strParam("what you are looking for, in words or as a question"),
			"tags":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "only documents carrying all of these tags"},
			"limit": map[string]any{"type": "integer", "description": "hits to return (default 6, max 20)"},
		}, "query"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Query string   `json:"query"`
				Tags  []string `json:"tags"`
				Limit int      `json:"limit"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("invalid input: " + err.Error()), nil
			}
			if strings.TrimSpace(a.Query) == "" {
				return actool.Errorf("query must not be empty"), nil
			}
			res, err := s.knowledgeSearch(ctx, a.Query, a.Tags, a.Limit)
			if err != nil {
				return actool.Errorf("knowledge search failed: " + err.Error()), nil
			}
			return jsonResult(res)
		})
}

func (s *Server) toolKnowledgeRead() actool.CoreTool {
	return roTool("knowledge_read",
		"Read consecutive sections of one knowledge base document, e.g. the sections around a knowledge_search hit (seq is the section number).",
		objSchema(map[string]any{
			"doc_id":   map[string]any{"type": "integer", "description": "document id from a knowledge_search hit"},
			"from_seq": map[string]any{"type": "integer", "description": "first section to return (default 0)"},
			"count":    map[string]any{"type": "integer", "description": "sections to return (default 4, max 12)"},
		}, "doc_id"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				DocID   int64 `json:"doc_id"`
				FromSeq int   `json:"from_seq"`
				Count   int   `json:"count"`
			}
			if err := json.Unmarshal(in, &a); err != nil {
				return actool.Errorf("invalid input: " + err.Error()), nil
			}
			if a.Count <= 0 {
				a.Count = 4
			}
			chunks, total, err := s.m.pg.ReadKnowledgeChunks(a.DocID, max(a.FromSeq, 0), min(a.Count, 12))
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(map[string]any{"doc_id": a.DocID, "sections_total": total, "sections": chunks})
		})
}

func (s *Server) seedKnowledgeTools() {
	bind, _ := json.Marshal(knowledgeAgents)
	for _, t := range s.knowledgeTools() {
		schema, _ := json.Marshal(t.InputSchema())
		if err := s.m.pg.SeedTool(t.Name(), t.Description(), schema, bind); err != nil {
			log.Printf("[knowledge] seed %s failed: %v", t.Name(), err)
		}
	}
	if v, _, _ := s.m.pg.GetSetting(knowledgeSeedFlag); v == "true" {
		return
	}
	for _, t := range s.knowledgeTools() {
		for _, ag := range knowledgeAgents {
			if err := s.m.pg.AddAgentToToolBinding(ag, []string{t.Name()}); err != nil {
				log.Printf("[knowledge] bind %s to %s failed: %v", t.Name(), ag, err)
				return
			}
		}
	}
	_ = s.m.pg.SetSetting(knowledgeSeedFlag, "true")
}

// ---- HTTP API ----

func knowledgeHTTPError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, db.ErrKnowledgeNotFound):
		writeErr(w, 404, err.Error())
	case errors.Is(err, db.ErrKnowledgeInvalid):
		writeErr(w, 400, err.Error())
	default:
		writeErr(w, 500, err.Error())
	}
}

func knowledgeID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

func toPieces(content string) []db.KnowledgePiece {
	ps := knowledge.Split(content)
	out := make([]db.KnowledgePiece, len(ps))
	for i, p := range ps {
		out[i] = db.KnowledgePiece{Heading: p.Heading, Content: p.Content}
	}
	return out
}

func (s *Server) knowledgeStatusPayload() map[string]any {
	cfg := s.knowledgeEmbedConfig()
	knowledgeStatusMu.Lock()
	st := knowledgeStatus
	knowledgeStatusMu.Unlock()
	out := map[string]any{
		"base_url": cfg.BaseURL, "model": cfg.Model, "key_set": cfg.Key != "", "enabled": cfg.Usable(),
		"running": st.Running, "last_error": st.LastError,
	}
	if !st.LastRun.IsZero() {
		out["last_run"] = st.LastRun
	}
	if total, embedded, err := s.m.pg.KnowledgeEmbedCounts(embedModelID(cfg)); err == nil {
		out["chunks"], out["embedded"] = total, embedded
	}
	return out
}

func (s *Server) listKnowledge(w http.ResponseWriter, r *http.Request) {
	docs, err := s.m.pg.ListKnowledgeDocs(embedModelID(s.knowledgeEmbedConfig()))
	if err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"docs": docs, "embedding": s.knowledgeStatusPayload()})
}

func (s *Server) getKnowledgeDoc(w http.ResponseWriter, r *http.Request) {
	doc, err := s.m.pg.GetKnowledgeDoc(knowledgeID(r), embedModelID(s.knowledgeEmbedConfig()))
	if err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	writeJSON(w, 200, doc)
}

type knowledgeDocInput struct {
	Title   string   `json:"title"`
	Source  string   `json:"source"`
	Tags    []string `json:"tags"`
	Content *string  `json:"content"`
	Enabled *bool    `json:"enabled"`
}

func (s *Server) createKnowledgeDoc(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxKnowledgeBody)
	var in knowledgeDocInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if in.Content == nil {
		writeErr(w, 400, "content is required")
		return
	}
	doc := &db.KnowledgeDoc{Title: in.Title, Source: in.Source, Tags: in.Tags, Content: *in.Content, Enabled: in.Enabled == nil || *in.Enabled}
	id, err := s.m.pg.SaveKnowledgeDoc(doc, toPieces(doc.Content))
	if err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	kickKnowledgeEmbedder()
	s.respondKnowledgeDoc(w, id, 201)
}

// updateKnowledgeDoc changes metadata; with content it also re-chunks the document.
func (s *Server) updateKnowledgeDoc(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxKnowledgeBody)
	id := knowledgeID(r)
	var in knowledgeDocInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	cur, err := s.m.pg.GetKnowledgeDoc(id, "")
	if err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	doc := &db.KnowledgeDoc{ID: id, Title: in.Title, Source: in.Source, Tags: in.Tags, Enabled: cur.Enabled}
	if in.Enabled != nil {
		doc.Enabled = *in.Enabled
	}
	if in.Content != nil {
		doc.Content = *in.Content
		_, err = s.m.pg.SaveKnowledgeDoc(doc, toPieces(doc.Content))
	} else {
		err = s.m.pg.UpdateKnowledgeDocMeta(doc)
	}
	if err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	kickKnowledgeEmbedder()
	s.respondKnowledgeDoc(w, id, 200)
}

func (s *Server) respondKnowledgeDoc(w http.ResponseWriter, id int64, code int) {
	doc, err := s.m.pg.GetKnowledgeDoc(id, embedModelID(s.knowledgeEmbedConfig()))
	if err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	doc.Content = "" // the client already has it
	writeJSON(w, code, doc)
}

func (s *Server) deleteKnowledgeDoc(w http.ResponseWriter, r *http.Request) {
	if err := s.m.pg.DeleteKnowledgeDoc(knowledgeID(r)); err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	knowledgeVersion.Add(1)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) searchKnowledgeAPI(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Query string   `json:"query"`
		Tags  []string `json:"tags"`
		Limit int      `json:"limit"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	res, err := s.knowledgeSearch(r.Context(), in.Query, in.Tags, in.Limit)
	if err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) reembedKnowledge(w http.ResponseWriter, r *http.Request) {
	if err := s.m.pg.ClearKnowledgeEmbeddings(); err != nil {
		knowledgeHTTPError(w, err)
		return
	}
	kickKnowledgeEmbedder()
	writeJSON(w, 200, s.knowledgeStatusPayload())
}

func (s *Server) getKnowledgeSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.knowledgeStatusPayload())
}

// putKnowledgeSettings saves the embedding endpoint. key: null keeps it, "" clears it; never echoed.
func (s *Server) putKnowledgeSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BaseURL *string `json:"base_url"`
		Model   *string `json:"model"`
		Key     *string `json:"key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if in.BaseURL != nil && strings.TrimSpace(*in.BaseURL) != "" {
		if err := knowledge.ValidateBaseURL(*in.BaseURL); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
	}
	for k, v := range map[string]*string{settingKnowledgeBaseURL: in.BaseURL, settingKnowledgeModel: in.Model, settingKnowledgeKey: in.Key} {
		if v == nil {
			continue
		}
		if err := s.m.pg.SetSetting(k, strings.TrimSpace(*v)); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	kickKnowledgeEmbedder()
	writeJSON(w, 200, s.knowledgeStatusPayload())
}

// testKnowledgeSettings embeds a probe text with the form's values (stored key when none is given).
func (s *Server) testKnowledgeSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BaseURL string `json:"base_url"`
		Model   string `json:"model"`
		Key     string `json:"key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	cfg := s.knowledgeEmbedConfig()
	if strings.TrimSpace(in.BaseURL) != "" {
		if err := knowledge.ValidateBaseURL(in.BaseURL); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		cfg.BaseURL = in.BaseURL
	}
	if strings.TrimSpace(in.Model) != "" {
		cfg.Model = in.Model
	}
	if strings.TrimSpace(in.Key) != "" {
		cfg.Key = in.Key
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	start := time.Now()
	vecs, err := knowledge.Embed(ctx, cfg, []string{"SQL injection in a login form"})
	res := map[string]any{"ok": err == nil, "elapsed_ms": time.Since(start).Milliseconds()}
	if err != nil {
		res["error"] = err.Error()
	} else {
		res["detail"] = fmt.Sprintf("%d dimensions", len(vecs[0]))
	}
	writeJSON(w, 200, res)
}
