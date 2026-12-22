//go:build ignore

package db

import (
	"path/filepath"
	"testing"

	"github.com/Autumn-27/norma/skill"
)

// Mirrors norma/skill's unexported maxSkillListingChars / maxSkillDescChars: the
// available-skills listing is re-sent every turn, clipped per description and,
// past the total budget, degraded to bare names.
const (
	skillListingBudget = 8000
	skillDescMax       = 500
)

// The visibility seed binds skills by name. A typo there binds nothing and fails
// silently at runtime, so every entry must match the frontmatter name of a
// shipped skill (norma keys skills by that name, not by directory).
func TestBuiltinSkillVisibilityMatchesShippedSkills(t *testing.T) {
	reg, err := skill.LoadDir(filepath.Join("..", "skills"))
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	for name, agents := range builtinSkillVisibility {
		s, ok := reg.Get(name)
		if !ok {
			t.Errorf("builtinSkillVisibility names %q, but no shipped skill has that frontmatter name", name)
			continue
		}
		if s.Description == "" {
			t.Errorf("%s: empty description; the model would only see its name", name)
		}
		if len(s.Description) > skillDescMax {
			t.Errorf("%s: description is %d chars, over the %d the listing keeps", name, len(s.Description), skillDescMax)
		}
		if len(agents) == 0 {
			t.Errorf("%s: no agents bound", name)
		}
	}
}

// Every shipped skill together must fit the listing budget with descriptions
// intact, leaving room for the user's own skills.
func TestShippedSkillListingFitsBudget(t *testing.T) {
	reg, err := skill.LoadDir(filepath.Join("..", "skills"))
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	used := 0
	for _, s := range reg.List() {
		used += len("\n- " + s.Name + ": " + s.Description)
	}
	// Keep a quarter of the budget free for user-installed skills.
	if limit := skillListingBudget * 3 / 4; used > limit {
		t.Errorf("shipped skills use %d listing chars, over %d (75%% of the %d budget); shorten descriptions", used, limit, skillListingBudget)
	}
}
