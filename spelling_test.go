package main

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// The app's text uses American spelling. This catches British spellings
// creeping back into the code, the panel and the user docs. Real game log
// lines (such as Minecraft's "Unable to initialise RCON") are allowed.
func TestAmericanSpelling(t *testing.T) {
	out, err := exec.Command("git", "ls-files").Output()
	if err != nil {
		t.Skip("not a git checkout")
	}
	british := regexp.MustCompile(`(?i)\b\w*(colour|favourite|behaviour|honour|recognis|organis|normalis|initialis|summaris|serialis|licence|greyed|labelled|apologis|cancelled|cancelling)\w*`)
	allowed := []string{"initialise RCON", "Initialising Server Systems", "Initialising RakNet", "ERROR_CANCELLED"}
	for _, f := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if strings.Contains(f, "testdata/") || strings.HasPrefix(f, "docs/dev/") || strings.HasSuffix(f, "FACTS.md") ||
			f == "spelling_test.go" || !regexp.MustCompile(`\.(go|js|css|html|md|txt|yml)$`).MatchString(f) {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
	lines:
		for i, line := range strings.Split(string(b), "\n") {
			for _, a := range allowed {
				if strings.Contains(line, a) {
					continue lines
				}
			}
			if w := british.FindString(line); w != "" {
				t.Errorf("%s:%d: %q is British spelling; the app uses American", f, i+1, w)
			}
		}
	}
}
