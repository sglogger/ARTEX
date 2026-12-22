//go:build ignore

package server

import (
	"testing"

	"github.com/Autumn-27/artex/db"
)

func samplingF64(v float64) *float64 { return &v }
func samplingInt(v int) *int         { return &v }

func TestNormalizeSampling(t *testing.T) {
	cases := []struct {
		name    string
		p       db.LLMProfile
		wantErr bool
		topKNil bool // expect TopK cleared after normalizing
	}{
		{name: "all unset", p: db.LLMProfile{Format: "openai"}},
		{name: "openai temp 2 ok", p: db.LLMProfile{Format: "openai", Temperature: samplingF64(2)}},
		{name: "openai temp 2.1 rejected", p: db.LLMProfile{Format: "openai", Temperature: samplingF64(2.1)}, wantErr: true},
		{name: "anthropic temp 1 ok", p: db.LLMProfile{Format: "anthropic", Temperature: samplingF64(1)}},
		{name: "anthropic temp 1.2 rejected", p: db.LLMProfile{Format: "anthropic", Temperature: samplingF64(1.2)}, wantErr: true},
		{name: "negative temp rejected", p: db.LLMProfile{Format: "openai", Temperature: samplingF64(-0.1)}, wantErr: true},
		{name: "temp 0 ok", p: db.LLMProfile{Format: "anthropic", Temperature: samplingF64(0)}},
		{name: "top_p 1 ok", p: db.LLMProfile{Format: "openai", TopP: samplingF64(1)}},
		{name: "top_p 1.01 rejected", p: db.LLMProfile{Format: "openai", TopP: samplingF64(1.01)}, wantErr: true},
		{name: "top_k 1 ok", p: db.LLMProfile{Format: "anthropic", TopK: samplingInt(1)}},
		{name: "top_k 0 rejected", p: db.LLMProfile{Format: "openai", TopK: samplingInt(0)}, wantErr: true},
		{name: "responses clears top_k", p: db.LLMProfile{Format: "openai-responses", TopK: samplingInt(40)}, topKNil: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := c.p
			err := normalizeSampling(&p)
			if (err != nil) != c.wantErr {
				t.Fatalf("err=%v, wantErr=%v", err, c.wantErr)
			}
			if c.topKNil && p.TopK != nil {
				t.Fatalf("top_k=%d, want cleared for %s", *p.TopK, p.Format)
			}
		})
	}
}
