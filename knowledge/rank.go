package knowledge

import (
	"sort"
	"sync"
)

// RRFK is the reciprocal rank fusion constant: a hit at rank r in one list scores 1/(RRFK+r).
const RRFK = 60

// MinSimilarity drops semantic hits below this cosine similarity, so a
// question without any related document does not return random chunks.
const MinSimilarity = 0.25

// Fuse merges ranked id lists by reciprocal rank fusion, best first.
func Fuse(lists ...[]int64) []int64 {
	score := map[int64]float64{}
	first := map[int64]int{}
	n := 0
	for _, l := range lists {
		for r, id := range l {
			score[id] += 1 / float64(RRFK+r+1)
			if _, ok := first[id]; !ok {
				first[id] = n
				n++
			}
		}
	}
	ids := make([]int64, 0, len(score))
	for id := range score {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if score[ids[i]] != score[ids[j]] {
			return score[ids[i]] > score[ids[j]]
		}
		return first[ids[i]] < first[ids[j]]
	})
	return ids
}

// Vector is one stored chunk vector (normalised).
type Vector struct {
	ChunkID int64
	Vec     []float32
}

// Index keeps the vectors of one embedding model in memory for brute-force
// cosine search; it is rebuilt when the stored vectors change.
type Index struct {
	mu      sync.RWMutex
	model   string
	version uint64
	vecs    []Vector
	loaded  bool
}

// Valid reports whether the index holds the vectors of model at version.
func (x *Index) Valid(model string, version uint64) bool {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.loaded && x.model == model && x.version == version
}

// Load replaces the index contents.
func (x *Index) Load(model string, version uint64, vecs []Vector) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.model, x.version, x.vecs, x.loaded = model, version, vecs, true
}

// Len is the number of vectors held.
func (x *Index) Len() int {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return len(x.vecs)
}

// Nearest returns up to k chunk ids most similar to q (similarity ≥ MinSimilarity), best first.
func (x *Index) Nearest(q []float32, k int) []int64 {
	x.mu.RLock()
	defer x.mu.RUnlock()
	type hit struct {
		id  int64
		sim float32
	}
	var hits []hit
	for _, v := range x.vecs {
		if s := Dot(q, v.Vec); s >= MinSimilarity {
			hits = append(hits, hit{v.ChunkID, s})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].sim != hits[j].sim {
			return hits[i].sim > hits[j].sim
		}
		return hits[i].id < hits[j].id
	})
	if len(hits) > k {
		hits = hits[:k]
	}
	out := make([]int64, len(hits))
	for i, h := range hits {
		out[i] = h.id
	}
	return out
}
