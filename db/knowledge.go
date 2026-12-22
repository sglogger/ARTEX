package db

import (
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Knowledge base limits.
const (
	MaxKnowledgeDocBytes = 2 << 20 // per document
	MaxKnowledgeTags     = 20
)

var (
	ErrKnowledgeNotFound = errors.New("knowledge document not found")
	ErrKnowledgeInvalid  = errors.New("invalid knowledge document")
)

// KnowledgeDoc is one user-supplied document. Content is only filled by GetKnowledgeDoc.
type KnowledgeDoc struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Source    string    `json:"source"`
	Tags      []string  `json:"tags"`
	Content   string    `json:"content,omitempty"`
	Enabled   bool      `json:"enabled"`
	Bytes     int       `json:"bytes"`
	Chunks    int       `json:"chunks"`
	Embedded  int       `json:"embedded"` // chunks with a vector of the current embedding model
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// KnowledgePiece is one chunk to store.
type KnowledgePiece struct {
	Heading string
	Content string
}

// KnowledgeChunk is one stored chunk with its document.
type KnowledgeChunk struct {
	ID      int64    `json:"chunk_id"`
	DocID   int64    `json:"doc_id"`
	Title   string   `json:"title"`
	Source  string   `json:"source,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	Seq     int      `json:"seq"`
	Heading string   `json:"heading,omitempty"`
	Content string   `json:"content"`
	Rank    float64  `json:"-"`
}

// NormalizeKnowledgeTags trims, lower-cases and de-duplicates tags.
func NormalizeKnowledgeTags(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// validateKnowledgeDoc normalises and checks a document; withContent also checks the content.
func validateKnowledgeDoc(doc *KnowledgeDoc, withContent bool) error {
	doc.Title = strings.TrimSpace(doc.Title)
	doc.Source = strings.TrimSpace(doc.Source)
	doc.Tags = NormalizeKnowledgeTags(doc.Tags)
	switch {
	case doc.Title == "":
		return fmt.Errorf("%w: title is required", ErrKnowledgeInvalid)
	case len(doc.Title) > 300 || len(doc.Source) > 1000:
		return fmt.Errorf("%w: title or source too long", ErrKnowledgeInvalid)
	case len(doc.Tags) > MaxKnowledgeTags:
		return fmt.Errorf("%w: at most %d tags", ErrKnowledgeInvalid, MaxKnowledgeTags)
	case !withContent:
		return nil
	case strings.TrimSpace(doc.Content) == "":
		return fmt.Errorf("%w: content is empty", ErrKnowledgeInvalid)
	case len(doc.Content) > MaxKnowledgeDocBytes:
		return fmt.Errorf("%w: content is larger than %d MiB", ErrKnowledgeInvalid, MaxKnowledgeDocBytes>>20)
	case strings.ContainsRune(doc.Content, 0):
		return fmt.Errorf("%w: content must be text", ErrKnowledgeInvalid)
	}
	return nil
}

const knowledgeDocCols = `d.id, d.title, d.source, d.tags, d.enabled, octet_length(d.content), d.created_at, d.updated_at,
 (SELECT count(*) FROM knowledge_chunks c WHERE c.doc_id=d.id),
 (SELECT count(*) FROM knowledge_chunks c WHERE c.doc_id=d.id AND c.embedding IS NOT NULL AND c.embed_model=$1)`

func scanKnowledgeDoc(sc interface{ Scan(...any) error }) (*KnowledgeDoc, error) {
	d := &KnowledgeDoc{}
	var tags []byte
	if err := sc.Scan(&d.ID, &d.Title, &d.Source, &tags, &d.Enabled, &d.Bytes, &d.CreatedAt, &d.UpdatedAt, &d.Chunks, &d.Embedded); err != nil {
		return nil, err
	}
	_ = json.Unmarshal(tags, &d.Tags)
	if d.Tags == nil {
		d.Tags = []string{}
	}
	return d, nil
}

// ListKnowledgeDocs returns all documents without content; embedModel decides what counts as embedded.
func (d *DB) ListKnowledgeDocs(embedModel string) ([]*KnowledgeDoc, error) {
	rows, err := d.Query(`SELECT `+knowledgeDocCols+` FROM knowledge_docs d ORDER BY lower(d.title), d.id`, embedModel)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*KnowledgeDoc{}
	for rows.Next() {
		doc, err := scanKnowledgeDoc(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, doc)
	}
	return out, rows.Err()
}

// GetKnowledgeDoc returns one document with its content.
func (d *DB) GetKnowledgeDoc(id int64, embedModel string) (*KnowledgeDoc, error) {
	doc, err := scanKnowledgeDoc(d.QueryRow(`SELECT `+knowledgeDocCols+` FROM knowledge_docs d WHERE d.id=$2`, embedModel, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrKnowledgeNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := d.QueryRow(`SELECT content FROM knowledge_docs WHERE id=$1`, id).Scan(&doc.Content); err != nil {
		return nil, err
	}
	return doc, nil
}

// SaveKnowledgeDoc creates (ID 0) or replaces a document and its chunks in one transaction.
// New chunks start without a vector; the embedder fills them in.
func (d *DB) SaveKnowledgeDoc(doc *KnowledgeDoc, pieces []KnowledgePiece) (int64, error) {
	if err := validateKnowledgeDoc(doc, true); err != nil {
		return 0, err
	}
	if len(pieces) == 0 {
		return 0, fmt.Errorf("%w: no text to index", ErrKnowledgeInvalid)
	}
	tags, _ := json.Marshal(doc.Tags)
	tx, err := d.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	id := doc.ID
	if id == 0 {
		err = tx.QueryRow(`INSERT INTO knowledge_docs(title,source,tags,content,enabled) VALUES($1,$2,$3::jsonb,$4,$5) RETURNING id`,
			doc.Title, doc.Source, string(tags), doc.Content, doc.Enabled).Scan(&id)
	} else {
		var res sql.Result
		res, err = tx.Exec(`UPDATE knowledge_docs SET title=$1,source=$2,tags=$3::jsonb,content=$4,enabled=$5 WHERE id=$6`,
			doc.Title, doc.Source, string(tags), doc.Content, doc.Enabled, id)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return 0, ErrKnowledgeNotFound
			}
			_, err = tx.Exec(`DELETE FROM knowledge_chunks WHERE doc_id=$1`, id)
		}
	}
	if err != nil {
		return 0, err
	}
	stmt, err := tx.Prepare(`INSERT INTO knowledge_chunks(doc_id,seq,heading,content) VALUES($1,$2,$3,$4)`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	for i, p := range pieces {
		if _, err := stmt.Exec(id, i, p.Heading, p.Content); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

// UpdateKnowledgeDocMeta changes title, source, tags and the enabled switch without re-chunking.
func (d *DB) UpdateKnowledgeDocMeta(doc *KnowledgeDoc) error {
	if err := validateKnowledgeDoc(doc, false); err != nil {
		return err
	}
	tags, _ := json.Marshal(doc.Tags)
	res, err := d.Exec(`UPDATE knowledge_docs SET title=$1,source=$2,tags=$3::jsonb,enabled=$4 WHERE id=$5`, doc.Title, doc.Source, string(tags), doc.Enabled, doc.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrKnowledgeNotFound
	}
	return nil
}

// DeleteKnowledgeDoc removes a document and its chunks.
func (d *DB) DeleteKnowledgeDoc(id int64) error {
	res, err := d.Exec(`DELETE FROM knowledge_docs WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrKnowledgeNotFound
	}
	return nil
}

const knowledgeChunkCols = `c.id, c.doc_id, d.title, d.source, d.tags, c.seq, c.heading, c.content`

func scanKnowledgeChunks(rows *sql.Rows, withRank bool) ([]KnowledgeChunk, error) {
	defer rows.Close()
	out := []KnowledgeChunk{}
	for rows.Next() {
		var c KnowledgeChunk
		var tags []byte
		dest := []any{&c.ID, &c.DocID, &c.Title, &c.Source, &tags, &c.Seq, &c.Heading, &c.Content}
		if withRank {
			dest = append(dest, &c.Rank)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(tags, &c.Tags)
		out = append(out, c)
	}
	return out, rows.Err()
}

// tagFilter matches documents carrying every given tag; an empty list matches all.
func tagFilter(tags []string) string {
	tags = NormalizeKnowledgeTags(tags)
	if len(tags) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(tags)
	return string(b)
}

// SearchKnowledgeText runs a keyword search over enabled documents (web-search
// syntax: words, "phrases", OR, -exclusions), best matches first.
func (d *DB) SearchKnowledgeText(query string, tags []string, limit int) ([]KnowledgeChunk, error) {
	if strings.TrimSpace(query) == "" {
		return []KnowledgeChunk{}, nil
	}
	rows, err := d.Query(`SELECT `+knowledgeChunkCols+`, ts_rank_cd(c.tsv, q) AS rank
 FROM knowledge_chunks c JOIN knowledge_docs d ON d.id=c.doc_id, websearch_to_tsquery('simple', $1) q
 WHERE d.enabled AND d.tags @> $2::jsonb AND c.tsv @@ q
 ORDER BY rank DESC, c.id LIMIT $3`, query, tagFilter(tags), limit)
	if err != nil {
		return nil, err
	}
	return scanKnowledgeChunks(rows, true)
}

// KnowledgeChunksByID loads chunks of enabled documents matching tags, in the order of ids.
func (d *DB) KnowledgeChunksByID(ids []int64, tags []string) ([]KnowledgeChunk, error) {
	if len(ids) == 0 {
		return []KnowledgeChunk{}, nil
	}
	b, _ := json.Marshal(ids)
	rows, err := d.Query(`SELECT `+knowledgeChunkCols+`
 FROM knowledge_chunks c JOIN knowledge_docs d ON d.id=c.doc_id
 WHERE c.id IN (SELECT jsonb_array_elements_text($1::jsonb)::bigint) AND d.enabled AND d.tags @> $2::jsonb`, string(b), tagFilter(tags))
	if err != nil {
		return nil, err
	}
	got, err := scanKnowledgeChunks(rows, false)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]KnowledgeChunk, len(got))
	for _, c := range got {
		byID[c.ID] = c
	}
	out := make([]KnowledgeChunk, 0, len(got))
	for _, id := range ids {
		if c, ok := byID[id]; ok {
			out = append(out, c)
		}
	}
	return out, nil
}

// ReadKnowledgeChunks returns up to n chunks of one enabled document from seq on.
func (d *DB) ReadKnowledgeChunks(docID int64, from, n int) ([]KnowledgeChunk, int, error) {
	var total int
	var enabled bool
	err := d.QueryRow(`SELECT d.enabled, (SELECT count(*) FROM knowledge_chunks c WHERE c.doc_id=d.id) FROM knowledge_docs d WHERE d.id=$1`, docID).Scan(&enabled, &total)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !enabled) {
		return nil, 0, ErrKnowledgeNotFound
	}
	if err != nil {
		return nil, 0, err
	}
	rows, err := d.Query(`SELECT `+knowledgeChunkCols+` FROM knowledge_chunks c JOIN knowledge_docs d ON d.id=c.doc_id
 WHERE c.doc_id=$1 AND c.seq>=$2 ORDER BY c.seq LIMIT $3`, docID, from, n)
	if err != nil {
		return nil, 0, err
	}
	out, err := scanKnowledgeChunks(rows, false)
	return out, total, err
}

// ---- embeddings ----

// EncodeVector stores a vector as little-endian float32 bytes.
func EncodeVector(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(f))
	}
	return b
}

// DecodeVector is the inverse of EncodeVector.
func DecodeVector(b []byte) []float32 {
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v
}

// KnowledgeChunksToEmbed returns chunks without a vector of model (oldest first).
func (d *DB) KnowledgeChunksToEmbed(model string, limit int) ([]KnowledgeChunk, error) {
	rows, err := d.Query(`SELECT `+knowledgeChunkCols+` FROM knowledge_chunks c JOIN knowledge_docs d ON d.id=c.doc_id
 WHERE c.embedding IS NULL OR c.embed_model<>$1 ORDER BY c.id LIMIT $2`, model, limit)
	if err != nil {
		return nil, err
	}
	return scanKnowledgeChunks(rows, false)
}

// SetKnowledgeEmbedding stores a chunk's vector. A chunk replaced meanwhile is silently skipped.
func (d *DB) SetKnowledgeEmbedding(chunkID int64, model string, v []float32) error {
	_, err := d.Exec(`UPDATE knowledge_chunks SET embedding=$1, embed_model=$2 WHERE id=$3`, EncodeVector(v), model, chunkID)
	return err
}

// KnowledgeVector is one stored vector.
type KnowledgeVector struct {
	ChunkID int64
	Vec     []float32
}

// KnowledgeVectors loads every vector of model (enabled and disabled documents;
// the caller filters through KnowledgeChunksByID).
func (d *DB) KnowledgeVectors(model string) ([]KnowledgeVector, error) {
	rows, err := d.Query(`SELECT id, embedding FROM knowledge_chunks WHERE embedding IS NOT NULL AND embed_model=$1`, model)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []KnowledgeVector
	for rows.Next() {
		var kv KnowledgeVector
		var b []byte
		if err := rows.Scan(&kv.ChunkID, &b); err != nil {
			return nil, err
		}
		kv.Vec = DecodeVector(b)
		out = append(out, kv)
	}
	return out, rows.Err()
}

// ClearKnowledgeEmbeddings drops every stored vector, so all chunks are embedded again.
func (d *DB) ClearKnowledgeEmbeddings() error {
	_, err := d.Exec(`UPDATE knowledge_chunks SET embedding=NULL, embed_model='' WHERE embedding IS NOT NULL`)
	return err
}

// KnowledgeEmbedCounts reports how many chunks exist and how many have a vector of model.
func (d *DB) KnowledgeEmbedCounts(model string) (total, embedded int, err error) {
	err = d.QueryRow(`SELECT count(*), count(*) FILTER (WHERE embedding IS NOT NULL AND embed_model=$1) FROM knowledge_chunks`, model).Scan(&total, &embedded)
	return
}
