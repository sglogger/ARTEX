// Package knowledge holds the pieces of the knowledge base that need no
// database: splitting documents into chunks, the client for an
// OpenAI-compatible embeddings endpoint, and ranking.
package knowledge

import (
	"strings"
	"unicode/utf8"
)

// Chunk sizes in characters (runes). A chunk aims for TargetChars and never
// exceeds MaxChars; long paragraphs are cut on line or word boundaries.
const (
	TargetChars = 1200
	MaxChars    = 2000
	MaxChunks   = 4000
)

// Piece is one chunk: the heading path it sits under and its text.
type Piece struct {
	Heading string
	Content string
}

// Split cuts a Markdown or plain-text document into chunks. Headings start a
// new chunk and are kept as the heading path ("A › B") of every chunk under
// them; paragraphs are packed up to TargetChars; fenced code blocks are not
// split at blank lines inside them.
func Split(text string) []Piece {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	var out []Piece
	var path []string // heading stack, index = level-1
	var buf strings.Builder
	heading := func() string { return strings.Join(nonEmpty(path), " › ") }

	flush := func() {
		body := strings.TrimSpace(buf.String())
		buf.Reset()
		if body == "" {
			return
		}
		for _, part := range hardSplit(body, MaxChars) {
			out = append(out, Piece{Heading: heading(), Content: part})
		}
	}
	addBlock := func(block string) {
		block = strings.TrimSpace(block)
		if block == "" {
			return
		}
		if buf.Len() > 0 && utf8.RuneCountInString(buf.String())+utf8.RuneCountInString(block) > TargetChars {
			flush()
		}
		if buf.Len() > 0 {
			buf.WriteString("\n\n")
		}
		buf.WriteString(block)
	}

	var block strings.Builder
	inFence := false
	fence := ""
	for _, line := range strings.Split(text, "\n") {
		trim := strings.TrimSpace(line)
		if inFence {
			block.WriteString(line + "\n")
			if strings.HasPrefix(trim, fence) {
				inFence = false
				addBlock(block.String())
				block.Reset()
			}
			continue
		}
		if f := fenceMarker(trim); f != "" {
			addBlock(block.String())
			block.Reset()
			inFence, fence = true, f
			block.WriteString(line + "\n")
			continue
		}
		if lvl, title := atxHeading(trim); lvl > 0 {
			addBlock(block.String())
			block.Reset()
			flush()
			for len(path) < lvl {
				path = append(path, "")
			}
			path = append(path[:lvl-1], title)
			continue
		}
		if trim == "" {
			addBlock(block.String())
			block.Reset()
			continue
		}
		block.WriteString(line + "\n")
	}
	addBlock(block.String())
	flush()
	if len(out) > MaxChunks {
		out = out[:MaxChunks]
	}
	return out
}

func nonEmpty(in []string) []string {
	var out []string
	for _, s := range in {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func fenceMarker(trim string) string {
	for _, f := range []string{"```", "~~~"} {
		if strings.HasPrefix(trim, f) {
			return f
		}
	}
	return ""
}

// atxHeading recognises "# Title" … "###### Title".
func atxHeading(trim string) (int, string) {
	lvl := 0
	for lvl < len(trim) && trim[lvl] == '#' {
		lvl++
	}
	if lvl == 0 || lvl > 6 || (len(trim) > lvl && trim[lvl] != ' ') {
		return 0, ""
	}
	title := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(trim[lvl:]), "#"))
	if title == "" {
		return 0, ""
	}
	return lvl, title
}

// hardSplit cuts text longer than max runes, preferring line breaks, then spaces.
func hardSplit(text string, max int) []string {
	var out []string
	for utf8.RuneCountInString(text) > max {
		r := []rune(text)
		cut := max
		if i := lastIndexRune(r[:max], '\n'); i > max/2 {
			cut = i
		} else if i := lastIndexRune(r[:max], ' '); i > max/2 {
			cut = i
		}
		out = append(out, strings.TrimSpace(string(r[:cut])))
		text = strings.TrimSpace(string(r[cut:]))
	}
	if text != "" {
		out = append(out, text)
	}
	return out
}

func lastIndexRune(r []rune, c rune) int {
	for i := len(r) - 1; i >= 0; i-- {
		if r[i] == c {
			return i
		}
	}
	return -1
}
