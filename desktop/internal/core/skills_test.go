package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestSkills(t *testing.T) {
	status := `{"version":"2.1.0","agents":[{"agent":"claude","configured":true,"installed":true,"current":true,"path":"/h/.claude/skills/termote-orchestrator"},` +
		`{"agent":"codex","configured":false},{"agent":"other","configured":true}]}`
	var ran [][]string
	var runErr error
	s := &Skills{Run: func(_ context.Context, argv []string) ([]byte, error) {
		ran = append(ran, argv)
		if has(argv, "status") {
			return []byte(status), nil
		}
		return nil, runErr
	}}
	tgt := NativeTarget("termote")
	st, err := s.Status(context.Background(), tgt)
	if err != nil || st.Version != "2.1.0" || len(st.Agents) != 2 || !st.Agents[0].Current || st.Agents[1].Configured {
		t.Fatalf("%+v %v", st, err)
	}
	for _, r := range []SkillsRequest{{"claude", "remove"}, {"all", "install"}, {"--agent", "install"}, {}} {
		if _, err := s.Change(context.Background(), tgt, r); err == nil {
			t.Errorf("%+v taken", r)
		}
	}
	ran = nil
	if _, err := s.Change(context.Background(), tgt, SkillsRequest{"codex", "uninstall"}); err != nil ||
		!slices.Equal(ran[0], []string{"termote", "skills", "uninstall", "--agent=codex"}) || !has(ran[1], "status") {
		t.Fatalf("change %v %q", err, ran)
	}
	runErr = &CommandError{Message: "x", Stderr: "[ERROR] Codex is not set up on this machine\n"}
	if _, err := s.Change(context.Background(), tgt, SkillsRequest{"codex", "install"}); !IsCLIRefusal(err) || !strings.Contains(err.Error(), "not set up") {
		t.Errorf("refused: %v", err)
	}
	runErr = &CommandError{Message: "unknown command: skills"}
	if _, err := s.Change(context.Background(), tgt, SkillsRequest{"codex", "install"}); !errors.Is(err, errSkillsOld) {
		t.Errorf("old change: %v", err)
	}
	s.Run = func(context.Context, []string) ([]byte, error) { return nil, runErr }
	if _, err := s.Status(context.Background(), tgt); !errors.Is(err, errSkillsOld) {
		t.Errorf("old: %v", err)
	}
	s.Run = func(context.Context, []string) ([]byte, error) { return nil, &CommandError{Message: "x"} }
	if _, err := s.Status(context.Background(), tgt); !IsCLIRefusal(err) {
		t.Errorf("refused status: %v", err)
	}
	s.Run = func(context.Context, []string) ([]byte, error) { return []byte("x"), nil }
	if _, err := s.Status(context.Background(), tgt); err == nil {
		t.Error("garbage")
	}
}
