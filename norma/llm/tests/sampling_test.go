//go:build ignore

package llm

import "testing"

func samplingF64(v float64) *float64 { return &v }
func samplingInt(v int) *int         { return &v }

// samplingStub returns a minimal successful stream for each wire format, so
// captureReq can run one request and hand back the body it sent.
func samplingStub(f Format) string {
	switch f {
	case FormatAnthropic:
		return sse(`data: {"type":"message_stop"}`, ``)
	case FormatOpenAIResponses:
		return sse2(event("response.completed", `{"type":"response.completed","response":{"status":"completed"}}`))
	default:
		return sse(`data: {"choices":[{"index":0,"delta":{"content":"ok"}}]}`, ``, `data: [DONE]`, ``)
	}
}

var samplingFormats = []Format{FormatOpenAI, FormatAnthropic, FormatOpenAIResponses}

// An untouched config must not add any sampling key, so upgrading the SDK
// cannot change what existing endpoints receive.
func TestSamplingOmittedByDefault(t *testing.T) {
	for _, f := range samplingFormats {
		req := CompletionRequest{MaxTokens: 64, Messages: []Message{UserText("hi")}}
		_, m := captureReq(t, Config{Format: f}, req, samplingStub(f))
		for _, key := range []string{"temperature", "top_p", "top_k"} {
			if _, ok := m[key]; ok {
				t.Errorf("format=%s: %s must be absent when unset, got %v", f, key, m[key])
			}
		}
	}
}

// Config-level sampling reaches the wire with the configured values.
func TestSamplingSentWhenSet(t *testing.T) {
	for _, f := range []Format{FormatOpenAI, FormatAnthropic} {
		cfg := Config{Format: f, Temperature: samplingF64(0.2), TopP: samplingF64(0.9), TopK: samplingInt(40)}
		req := CompletionRequest{MaxTokens: 64, Messages: []Message{UserText("hi")}}
		_, m := captureReq(t, cfg, req, samplingStub(f))
		if v, _ := m["temperature"].(float64); v != 0.2 {
			t.Errorf("format=%s: temperature=%v, want 0.2", f, m["temperature"])
		}
		if v, _ := m["top_p"].(float64); v != 0.9 {
			t.Errorf("format=%s: top_p=%v, want 0.9", f, m["top_p"])
		}
		if v, _ := m["top_k"].(float64); v != 40 {
			t.Errorf("format=%s: top_k=%v, want 40", f, m["top_k"])
		}
	}
}

// A temperature of 0 is a real setting (deterministic sampling), not "unset":
// it must be sent, which is why the fields are pointers.
func TestSamplingZeroTemperatureIsSent(t *testing.T) {
	for _, f := range samplingFormats {
		cfg := Config{Format: f, Temperature: samplingF64(0)}
		req := CompletionRequest{MaxTokens: 64, Messages: []Message{UserText("hi")}}
		_, m := captureReq(t, cfg, req, samplingStub(f))
		v, ok := m["temperature"].(float64)
		if !ok || v != 0 {
			t.Errorf("format=%s: temperature=%v (present=%v), want 0", f, m["temperature"], ok)
		}
	}
}

// A per-request temperature (e.g. a low-temperature review call) wins over the
// profile default.
func TestSamplingRequestTemperatureOverridesConfig(t *testing.T) {
	for _, f := range samplingFormats {
		cfg := Config{Format: f, Temperature: samplingF64(0.7)}
		req := CompletionRequest{MaxTokens: 64, Temperature: samplingF64(0.1), Messages: []Message{UserText("hi")}}
		_, m := captureReq(t, cfg, req, samplingStub(f))
		if v, _ := m["temperature"].(float64); v != 0.1 {
			t.Errorf("format=%s: temperature=%v, want the per-request 0.1", f, m["temperature"])
		}
	}
}

// The Responses API has no top_k; it must never be sent there, while
// temperature and top_p still are.
func TestResponsesNeverSendsTopK(t *testing.T) {
	cfg := Config{Format: FormatOpenAIResponses, Temperature: samplingF64(0.3), TopP: samplingF64(0.8), TopK: samplingInt(20)}
	req := CompletionRequest{MaxTokens: 64, Messages: []Message{UserText("hi")}}
	_, m := captureReq(t, cfg, req, samplingStub(FormatOpenAIResponses))
	if _, ok := m["top_k"]; ok {
		t.Fatalf("responses must not send top_k, got %v", m["top_k"])
	}
	if v, _ := m["temperature"].(float64); v != 0.3 {
		t.Errorf("temperature=%v, want 0.3", m["temperature"])
	}
	if v, _ := m["top_p"].(float64); v != 0.8 {
		t.Errorf("top_p=%v, want 0.8", m["top_p"])
	}
}
