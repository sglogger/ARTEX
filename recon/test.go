package recon

import (
	"context"
	"fmt"
	"strings"
)

// TestSource checks that one source answers with the current settings; key,
// when non-empty, overrides the stored key or URL so the UI can test before saving.
func (s *Service) TestSource(ctx context.Context, source, key string) (string, error) {
	info, ok := SourceByID(source)
	if !ok {
		return "", fmt.Errorf("unknown source %q", source)
	}
	cfg := s.settings()
	if key = strings.TrimSpace(key); key != "" {
		keys := map[string]string{}
		for k, v := range cfg.Keys {
			keys[k] = v
		}
		keys[source] = key
		cfg.Keys = keys
	}
	cfg.Enabled = map[string]bool{source: true}
	if ok, why := cfg.usable(source); !ok {
		return "", fmt.Errorf("%s", why)
	}
	ctx = withLive(ctx)
	switch info.ID {
	case SourceCrtSh:
		names, _, err := s.crtsh(ctx, cfg, "crt.sh")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%d names logged for crt.sh", len(names)), nil
	case SourceShodan:
		return s.shodanTest(ctx, cfg)
	case SourceCensys:
		return s.censysTest(ctx, cfg)
	case SourceFlareSolverr:
		return s.flareSolverrTest(ctx, cfg)
	}
	return "", fmt.Errorf("no test for %q", source)
}
