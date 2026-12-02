//go:build ignore

package intercept

import (
	"regexp"
	"testing"

	"github.com/Autumn-27/artex/db"
)

func regexRule(pattern string) compiledRule {
	return compiledRule{
		InterceptRule: db.InterceptRule{MatchTarget: "tool_input", MatchType: "regex", Pattern: pattern},
		re:            regexp.MustCompile(pattern),
	}
}

func containsRule(pattern string) compiledRule {
	return compiledRule{
		InterceptRule: db.InterceptRule{MatchTarget: "tool_input", MatchType: "contains", Pattern: pattern},
	}
}

// A dangerous command hidden behind a JSON-escaped newline must still be caught.
// On the raw JSON bytes the pattern reads `\nrm`, so `\brm\b` never fires; the
// decoded string value "cd /tmp\nrm -rf /var/www" restores the word boundary.
func TestRuleMatchesDecodedValue(t *testing.T) {
	input := []byte(`{"command":"cd /tmp\nrm -rf /var/www"}`)
	rule := regexRule(`\brm\b`)

	if rule.matchString(string(input)) {
		t.Fatal("precondition failed: raw JSON unexpectedly matched; test no longer proves the decode path")
	}
	if !ruleMatches(rule, "bash", input, inputStrings(input)) {
		t.Error("ruleMatches should match the decoded command value")
	}
}

func TestRuleMatchesNestedAndContains(t *testing.T) {
	input := []byte(`{"steps":[{"run":"true"},{"run":"sqlmap -u http://t/"}],"meta":{"note":"benign"}}`)

	if !ruleMatches(regexRule(`\bsqlmap\b`), "bash", input, inputStrings(input)) {
		t.Error("regex rule should match a value nested in an array")
	}
	if !ruleMatches(containsRule("sqlmap"), "bash", input, inputStrings(input)) {
		t.Error("contains rule should match a value nested in an array")
	}
	if ruleMatches(regexRule(`\bnikto\b`), "bash", input, inputStrings(input)) {
		t.Error("rule should not match when the token is absent")
	}
}

func TestInputStrings(t *testing.T) {
	got := inputStrings([]byte(`{"a":"x","b":["y",{"c":"z"}],"n":1,"ok":true}`))
	want := map[string]bool{"x": true, "y": true, "z": true}
	if len(got) != len(want) {
		t.Fatalf("got %d strings %v, want %d", len(got), got, len(want))
	}
	for _, s := range got {
		if !want[s] {
			t.Errorf("unexpected string value %q (object keys and non-strings must be skipped)", s)
		}
	}
	if inputStrings([]byte(`not json`)) != nil {
		t.Error("invalid JSON must yield nil, not a partial result")
	}
}
