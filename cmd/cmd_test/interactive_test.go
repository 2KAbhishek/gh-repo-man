package cmd_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/2KAbhishek/gh-repo-man/cmd"
)

func TestNextSort(t *testing.T) {
	tests := []struct {
		current string
		want    string
	}{
		{"", "stars"},
		{"updated", "stars"},
		{"pushed", "stars"},
		{"stars", "name"},
		{"language", "updated"},
		{"unknown", "updated"},
	}
	for _, tt := range tests {
		if got := cmd.NextSort(tt.current); got != tt.want {
			t.Errorf("NextSort(%q) = %q, want %q", tt.current, got, tt.want)
		}
	}
}

func TestNextRepoType(t *testing.T) {
	tests := []struct {
		current string
		want    string
	}{
		{"", "private"},
		{"private", "forked"},
		{"forked", "archived"},
		{"archived", "template"},
		{"template", ""},
		{"unknown", ""},
	}
	for _, tt := range tests {
		if got := cmd.NextRepoType(tt.current); got != tt.want {
			t.Errorf("NextRepoType(%q) = %q, want %q", tt.current, got, tt.want)
		}
	}
}

func TestExtractAndNextLanguage(t *testing.T) {
	repos := []cmd.Repo{
		{Name: "a", PrimaryLanguage: cmd.Language{Name: "TypeScript"}},
		{Name: "b", PrimaryLanguage: cmd.Language{Name: "Go"}},
		{Name: "c", PrimaryLanguage: cmd.Language{Name: "go"}},
		{Name: "d", PrimaryLanguage: cmd.Language{Name: ""}},
		{Name: "e", PrimaryLanguage: cmd.Language{Name: "Python"}},
	}

	gotLangs := cmd.ExtractLanguages(repos)
	wantLangs := []string{"Go", "Python", "TypeScript"}
	if !reflect.DeepEqual(gotLangs, wantLangs) {
		t.Fatalf("ExtractLanguages() = %v, want %v", gotLangs, wantLangs)
	}

	steps := []struct {
		current string
		want    string
	}{
		{"", "Go"},
		{"Go", "Python"},
		{"python", "TypeScript"},
		{"TypeScript", ""},
		{"Rust", ""},
	}
	for _, s := range steps {
		if got := cmd.NextLanguage(repos, s.current); got != s.want {
			t.Errorf("NextLanguage(%q) = %q, want %q", s.current, got, s.want)
		}
	}

	if got := cmd.NextLanguage(nil, "Go"); got != "" {
		t.Errorf("NextLanguage(nil, Go) = %q, want empty", got)
	}
}

func TestBuildInteractiveHeader(t *testing.T) {
	state := cmd.InteractiveState{Affiliations: "owner", SortBy: "updated", Language: "", RepoType: ""}
	got := cmd.BuildInteractiveHeader("", state)
	want := "Ctrl+r: refresh | Ctrl+o: scope [owner] | Ctrl+s: sort [updated] | Ctrl+l: lang [all] | Ctrl+x: type [all]"
	if got != want {
		t.Errorf("BuildInteractiveHeader(current) = %q, want %q", got, want)
	}

	other := cmd.BuildInteractiveHeader("torvalds", cmd.InteractiveState{SortBy: "stars", Language: "C", RepoType: "private"})
	wantOther := "Ctrl+r: refresh | Ctrl+s: sort [stars] | Ctrl+l: lang [C] | Ctrl+x: type [private]"
	if other != wantOther {
		t.Errorf("BuildInteractiveHeader(other) = %q, want %q", other, wantOther)
	}
}

func TestListCmdCycleActions(t *testing.T) {
	ts := setupMockTest(t)
	defer ts.cleanup()

	if err := cmd.SaveReposToCacheForAffiliations("", "owner", []cmd.Repo{
		{Name: "r1", Owner: cmd.Owner{Login: "user"}, PrimaryLanguage: cmd.Language{Name: "Go"}, IsPrivate: true},
		{Name: "r2", Owner: cmd.Owner{Login: "user"}, PrimaryLanguage: cmd.Language{Name: "Python"}, IsPrivate: false},
	}); err != nil {
		t.Fatalf("failed to seed owner cache: %v", err)
	}

	stateFile := filepath.Join(t.TempDir(), "state.json")
	initState := cmd.InteractiveState{Affiliations: "owner", SortBy: "updated"}
	initData, _ := json.Marshal(initState)
	if err := os.WriteFile(stateFile, initData, 0o600); err != nil {
		t.Fatalf("failed to write state file: %v", err)
	}

	defer func() {
		_ = cmd.ListCmd.Flags().Set("cycle-action", "")
		_ = cmd.ListCmd.Flags().Set("cycle", "")
		_ = cmd.ListCmd.Flags().Set("state-file", "")
		_ = cmd.ListCmd.Flags().Set("user", "")
	}()

	// Cycle sort: updated -> stars
	out, err := captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--state-file", stateFile, "--cycle-action", "sort"})
		return cmd.ListCmd.Root().Execute()
	})
	if err != nil {
		t.Fatalf("cycle sort failed: %v", err)
	}
	if !strings.Contains(out, "sort [stars]") {
		t.Errorf("expected sort [stars] in header action, got: %q", out)
	}
	if strings.Contains(out, "--sort ") || strings.Contains(out, "--type ") || strings.Contains(out, "--language ") {
		t.Errorf("reload command should rely solely on --state-file, got: %q", out)
	}

	// Cycle type: all -> private
	out, err = captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--state-file", stateFile, "--cycle-action", "type"})
		return cmd.ListCmd.Root().Execute()
	})
	if err != nil {
		t.Fatalf("cycle type failed: %v", err)
	}
	if !strings.Contains(out, "type [private]") {
		t.Errorf("expected type [private] in header action, got: %q", out)
	}

	// Cycle language (respects active private type filter -> only Go, not Python)
	out, err = captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--state-file", stateFile, "--cycle-action", "language"})
		return cmd.ListCmd.Root().Execute()
	})
	if err != nil {
		t.Fatalf("cycle language failed: %v", err)
	}
	if !strings.Contains(out, "lang [Go]") {
		t.Errorf("expected lang [Go] in header action, got: %q", out)
	}

	// Next language wraps back to all since only Go matches private
	out, err = captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--state-file", stateFile, "--cycle-action", "language"})
		return cmd.ListCmd.Root().Execute()
	})
	if err != nil {
		t.Fatalf("second cycle language failed: %v", err)
	}
	if !strings.Contains(out, "lang [all]") {
		t.Errorf("expected lang [all] after wrap, got: %q", out)
	}

	// Reject cycling scope when --user is set
	_, err = captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--user", "someuser", "--state-file", stateFile, "--cycle-action", "scope"})
		return cmd.ListCmd.Root().Execute()
	})
	if err == nil {
		t.Fatal("expected error cycling scope with --user set")
	}

	// Verify state file persisted sort=stars, type=private, language="", affiliations=owner
	raw, err := os.ReadFile(stateFile)
	if err != nil {
		t.Fatalf("failed to read state file: %v", err)
	}
	var final cmd.InteractiveState
	if err := json.Unmarshal(raw, &final); err != nil {
		t.Fatalf("failed to decode state file JSON %q: %v", string(raw), err)
	}
	if final.Affiliations != "owner" || final.SortBy != "stars" || final.RepoType != "private" || final.Language != "" {
		t.Errorf("unexpected final state: %+v", final)
	}
}
