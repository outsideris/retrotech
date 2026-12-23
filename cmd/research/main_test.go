package main

import (
	"strings"
	"testing"
)

func TestLauncherQuotesItsPaths(t *testing.T) {
	s := launcherScript("/Applications/My Tools/research", "/Users/example/host's report", "/Users/example/skill")
	if !strings.Contains(s, "exec '/Applications/My Tools/research'") || !strings.Contains(s, `host'\''s report`) {
		t.Fatalf("paths are not quoted:\n%s", s)
	}
}

// The skill was lost once while it lived only in ~/.codex/skills on one Mac;
// the default now names the link in Codex's user skill folder.
func TestDefaultSkillIsTheCodexUserSkillLink(t *testing.T) {
	if got := defaultSkillDir("/Users/example"); got != "/Users/example/.agents/skills/research-retrotech" {
		t.Fatalf("default skill directory = %s", got)
	}
}
