//go:build ignore

package db

import (
	"errors"
	"testing"
)

func knowledgeTestDB(t *testing.T) *DB {
	t.Helper()
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func saveKnowledgeTestDoc(t *testing.T, d *DB, doc *KnowledgeDoc, pieces ...KnowledgePiece) int64 {
	t.Helper()
	id, err := d.SaveKnowledgeDoc(doc, pieces)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteKnowledgeDoc(id) })
	return id
}

func TestKnowledgeDocLifecycleAndSearch(t *testing.T) {
	d := knowledgeTestDB(t)
	id := saveKnowledgeTestDoc(t, d, &KnowledgeDoc{Title: "zzkb Oracle notes", Source: "wiki", Tags: []string{" SQLi ", "sqli", "Oracle"}, Content: "body", Enabled: true},
		KnowledgePiece{Heading: "Blind", Content: "zzkbterm time based probe with DBMS_PIPE"},
		KnowledgePiece{Heading: "Errors", Content: "zzkbterm error based extraction via utl_inaddr"},
		KnowledgePiece{Heading: "Other", Content: "unrelated text"})
	other := saveKnowledgeTestDoc(t, d, &KnowledgeDoc{Title: "zzkb disabled", Content: "x", Enabled: false},
		KnowledgePiece{Content: "zzkbterm hidden in a disabled document"})

	doc, err := d.GetKnowledgeDoc(id, "m")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Chunks != 3 || doc.Embedded != 0 || doc.Content != "body" || len(doc.Tags) != 2 || doc.Tags[0] != "sqli" || doc.Tags[1] != "oracle" {
		t.Fatalf("doc %+v", doc)
	}

	hits, err := d.SearchKnowledgeText("zzkbterm", nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 2 || hits[0].DocID != id || hits[0].Title != "zzkb Oracle notes" {
		t.Fatalf("keyword hits must skip disabled documents: %+v", hits)
	}
	if h, _ := d.SearchKnowledgeText(`zzkbterm -utl_inaddr`, nil, 10); len(h) != 1 || h[0].Heading != "Blind" {
		t.Errorf("exclusion syntax: %+v", h)
	}
	if h, _ := d.SearchKnowledgeText("zzkbterm", []string{"ORACLE", "sqli"}, 10); len(h) != 2 {
		t.Errorf("tags are matched case-insensitively and all must match: %+v", h)
	}
	if h, _ := d.SearchKnowledgeText("zzkbterm", []string{"web"}, 10); len(h) != 0 {
		t.Errorf("tag filter: %+v", h)
	}

	// Chunk lookup keeps the requested order and drops disabled documents.
	ids := []int64{hits[1].ID, hits[0].ID}
	byID, err := d.KnowledgeChunksByID(ids, nil)
	if err != nil || len(byID) != 2 || byID[0].ID != ids[0] {
		t.Fatalf("by id %+v %v", byID, err)
	}

	// Metadata update without re-chunking, then a content update that re-chunks.
	if err := d.UpdateKnowledgeDocMeta(&KnowledgeDoc{ID: other, Title: "zzkb enabled now", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if h, _ := d.SearchKnowledgeText("zzkbterm", nil, 10); len(h) != 3 {
		t.Errorf("enabling a document makes it searchable: %d hits", len(h))
	}
	if _, err := d.SaveKnowledgeDoc(&KnowledgeDoc{ID: id, Title: "zzkb Oracle notes", Content: "new", Enabled: true}, []KnowledgePiece{{Content: "replaced zzkbnew"}}); err != nil {
		t.Fatal(err)
	}
	chunks, total, err := d.ReadKnowledgeChunks(id, 0, 10)
	if err != nil || total != 1 || len(chunks) != 1 || chunks[0].Content != "replaced zzkbnew" {
		t.Fatalf("re-chunk: %+v total=%d err=%v", chunks, total, err)
	}

	if _, err := d.SaveKnowledgeDoc(&KnowledgeDoc{ID: 1 << 60, Title: "x", Content: "x"}, []KnowledgePiece{{Content: "x"}}); !errors.Is(err, ErrKnowledgeNotFound) {
		t.Errorf("update of a missing doc: %v", err)
	}
	if _, err := d.SaveKnowledgeDoc(&KnowledgeDoc{Title: " ", Content: "x"}, []KnowledgePiece{{Content: "x"}}); !errors.Is(err, ErrKnowledgeInvalid) {
		t.Errorf("empty title: %v", err)
	}
	if _, _, err := d.ReadKnowledgeChunks(1<<60, 0, 1); !errors.Is(err, ErrKnowledgeNotFound) {
		t.Errorf("read of a missing doc: %v", err)
	}
}

func TestKnowledgeEmbeddings(t *testing.T) {
	d := knowledgeTestDB(t)
	id := saveKnowledgeTestDoc(t, d, &KnowledgeDoc{Title: "zzkb vectors", Content: "x", Enabled: true},
		KnowledgePiece{Content: "one"}, KnowledgePiece{Content: "two"})
	todo, err := d.KnowledgeChunksToEmbed("zzkb-model@test", 1000)
	if err != nil {
		t.Fatal(err)
	}
	var mine []KnowledgeChunk
	for _, c := range todo {
		if c.DocID == id {
			mine = append(mine, c)
		}
	}
	if len(mine) != 2 {
		t.Fatalf("both chunks need a vector: %+v", mine)
	}
	if err := d.SetKnowledgeEmbedding(mine[0].ID, "zzkb-model@test", []float32{0.5, -0.25, 1}); err != nil {
		t.Fatal(err)
	}
	vecs, err := d.KnowledgeVectors("zzkb-model@test")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range vecs {
		if v.ChunkID == mine[0].ID {
			found = len(v.Vec) == 3 && v.Vec[0] == 0.5 && v.Vec[1] == -0.25 && v.Vec[2] == 1
		}
	}
	if !found {
		t.Fatalf("vector round trip failed: %+v", vecs)
	}
	if doc, _ := d.GetKnowledgeDoc(id, "zzkb-model@test"); doc.Embedded != 1 {
		t.Errorf("embedded count %d", doc.Embedded)
	}
	// Another model needs its own vectors.
	if todo, _ := d.KnowledgeChunksToEmbed("other@test", 1000); !containsChunk(todo, mine[0].ID) {
		t.Error("a vector of another model must be replaced")
	}
}

func containsChunk(cs []KnowledgeChunk, id int64) bool {
	for _, c := range cs {
		if c.ID == id {
			return true
		}
	}
	return false
}
