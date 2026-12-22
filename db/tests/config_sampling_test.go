//go:build ignore

package db

import "testing"

func samplingF64(v float64) *float64 { return &v }
func samplingInt(v int) *int         { return &v }

// TestProfileSamplingRoundTrip pins the nullable sampling columns through the
// whole read/write surface: insert, the keyed and the list load (two separate
// column lists), and both UPDATE branches (blank key keeps the stored key, a new
// key replaces it). The columns are appended after the retry columns, so a
// miscounted list would shift the Scan targets — this test catches that. It also
// checks that NULL survives as nil, because nil means "not sent".
func TestProfileSamplingRoundTrip(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { d.Close() })

	id, err := d.SaveProfile(&LLMProfile{
		Name: "t-sampling", Format: "openai", Model: "m", APIKey: "k",
		Temperature: samplingF64(0.25), TopP: samplingF64(0.9), TopK: samplingInt(40),
		MaxTokens: 1024, // a neighbouring column, to catch a shifted Scan
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Exec(`DELETE FROM llm_profiles WHERE id=$1`, id) })

	check := func(where string, p *LLMProfile, temp, topP *float64, topK *int) {
		t.Helper()
		if !eqF64(p.Temperature, temp) || !eqF64(p.TopP, topP) || !eqInt(p.TopK, topK) {
			t.Fatalf("%s: temperature=%v top_p=%v top_k=%v, want %v %v %v",
				where, fmtF64(p.Temperature), fmtF64(p.TopP), fmtInt(p.TopK), fmtF64(temp), fmtF64(topP), fmtInt(topK))
		}
		if p.MaxTokens != 1024 {
			t.Fatalf("%s: max_tokens=%d, want 1024 (column list shifted?)", where, p.MaxTokens)
		}
	}

	p, err := d.ProfileByID(id)
	if err != nil || p == nil {
		t.Fatalf("ProfileByID: %v, p=%v", err, p)
	}
	check("keyed load", p, samplingF64(0.25), samplingF64(0.9), samplingInt(40))

	ps, err := d.ListProfiles()
	if err != nil {
		t.Fatal(err)
	}
	var found *LLMProfile
	for _, x := range ps {
		if x.ID == id {
			found = x
		}
	}
	if found == nil {
		t.Fatal("profile missing from ListProfiles")
	}
	check("list load", found, samplingF64(0.25), samplingF64(0.9), samplingInt(40))

	// Blank key: the "keep existing key" UPDATE branch. Clear temperature to NULL
	// and change top_k, to prove nil is written as NULL and read back as nil.
	p.APIKey = ""
	p.Temperature = nil
	p.TopK = samplingInt(8)
	if _, err := d.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	p, _ = d.ProfileByID(id)
	check("blank-key update", p, nil, samplingF64(0.9), samplingInt(8))

	// New key: the other UPDATE branch, with its own column list.
	p.APIKey = "k2"
	p.Temperature = samplingF64(0)
	p.TopP = nil
	p.TopK = nil
	if _, err := d.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	p, _ = d.ProfileByID(id)
	check("key update", p, samplingF64(0), nil, nil)
}

// The CHECK constraint is the last line of defence behind the API validation.
func TestProfileSamplingCheckRejectsOutOfRange(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { d.Close() })

	for name, p := range map[string]*LLMProfile{
		"temperature>2": {Temperature: samplingF64(2.5)},
		"top_p>1":       {TopP: samplingF64(1.5)},
		"top_k<1":       {TopK: samplingInt(0)},
	} {
		p.Name, p.Format, p.Model, p.APIKey = "t-sampling-bad-"+name, "openai", "m", "k"
		id, err := d.SaveProfile(p)
		if err == nil {
			d.Exec(`DELETE FROM llm_profiles WHERE id=$1`, id)
			t.Errorf("%s: insert succeeded, want CHECK violation", name)
		}
	}
}

func eqF64(a, b *float64) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }
func eqInt(a, b *int) bool     { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

func fmtF64(p *float64) any {
	if p == nil {
		return "nil"
	}
	return *p
}

func fmtInt(p *int) any {
	if p == nil {
		return "nil"
	}
	return *p
}
