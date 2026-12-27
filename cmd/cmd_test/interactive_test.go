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
	want := "owner · updated · l:all · t:all | Ctrl: o:scope s:sort l:lang x:type r:reload"
	if got != want {
		t.Errorf("BuildInteractiveHeader(current) = %q, want %q", got, want)
	}

	other := cmd.BuildInteractiveHeader("torvalds", cmd.InteractiveState{SortBy: "stars", Language: "C", RepoType: "private"})
	wantOther := "stars · l:C · t:private | Ctrl: s:sort l:lang x:type r:reload"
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
	if !strings.Contains(out, "owner · stars · l:all · t:all") {
		t.Errorf("expected updated sort state in header action, got: %q", out)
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
	if !strings.Contains(out, "t:private") {
		t.Errorf("expected t:private in header action, got: %q", out)
	}

	// Cycle language (respects active private type filter -> only Go, not Python)
	out, err = captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--state-file", stateFile, "--cycle-action", "language"})
		return cmd.ListCmd.Root().Execute()
	})
	if err != nil {
		t.Fatalf("cycle language failed: %v", err)
	}
	if !strings.Contains(out, "l:Go") {
		t.Errorf("expected l:Go in header action, got: %q", out)
	}

	// Next language wraps back to all since only Go matches private
	out, err = captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--state-file", stateFile, "--cycle-action", "language"})
		return cmd.ListCmd.Root().Execute()
	})
	if err != nil {
		t.Fatalf("second cycle language failed: %v", err)
	}
	if !strings.Contains(out, "l:all") {
		t.Errorf("expected l:all after wrap, got: %q", out)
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

func TestBuildInteractiveBindings(t *testing.T) {
	state := cmd.InteractiveState{Affiliations: "owner", SortBy: "updated"}

	t.Run("authenticated user with transform", func(t *testing.T) {
		args := cmd.BuildInteractiveBindings("", "/tmp/state.json", state, true)
		joined := strings.Join(args, " ")
		for _, want := range []string{"ctrl-o:transform(", "ctrl-s:transform(", "ctrl-l:transform(", "ctrl-x:transform(", "--cycle-action scope", "--cycle-action sort", "--cycle-action language", "--cycle-action type"} {
			if !strings.Contains(joined, want) {
				t.Errorf("expected %q in bindings, got: %s", want, joined)
			}
		}
	})

	t.Run("other user omits ctrl-o and uses reload fallback", func(t *testing.T) {
		args := cmd.BuildInteractiveBindings("torvalds", "/tmp/state.json", state, false)
		joined := strings.Join(args, " ")
		if strings.Contains(joined, "ctrl-o:") {
			t.Errorf("expected ctrl-o to be omitted for other user, got: %s", joined)
		}
		for _, want := range []string{"ctrl-s:reload(", "ctrl-l:reload(", "ctrl-x:reload(", "--cycle sort", "--cycle language", "--cycle type"} {
			if !strings.Contains(joined, want) {
				t.Errorf("expected %q in bindings, got: %s", want, joined)
			}
		}
	})
}

func TestReadInteractiveStateCompatibility(t *testing.T) {
	tmpDir := t.TempDir()
	fallback := cmd.InteractiveState{Affiliations: "owner", SortBy: "updated", Language: "Go", RepoType: "private"}

	t.Run("valid JSON", func(t *testing.T) {
		path := filepath.Join(tmpDir, "valid.json")
		if err := os.WriteFile(path, []byte(`{"affiliations":"all","sort_by":"stars","language":"Rust","repo_type":"forked"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		got := cmd.ReadInteractiveState(path, fallback)
		want := cmd.InteractiveState{Affiliations: "all", SortBy: "stars", Language: "Rust", RepoType: "forked"}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("legacy plain-text affiliation", func(t *testing.T) {
		path := filepath.Join(tmpDir, "legacy.txt")
		if err := os.WriteFile(path, []byte("all"), 0o600); err != nil {
			t.Fatal(err)
		}
		got := cmd.ReadInteractiveState(path, fallback)
		want := fallback
		want.Affiliations = "all"
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("corrupt JSON falls back", func(t *testing.T) {
		path := filepath.Join(tmpDir, "corrupt.json")
		if err := os.WriteFile(path, []byte("{not-valid"), 0o600); err != nil {
			t.Fatal(err)
		}
		got := cmd.ReadInteractiveState(path, fallback)
		if got != fallback {
			t.Errorf("got %+v, want %+v", got, fallback)
		}
	})

	t.Run("missing file falls back", func(t *testing.T) {
		got := cmd.ReadInteractiveState(filepath.Join(tmpDir, "missing.json"), fallback)
		if got != fallback {
			t.Errorf("got %+v, want %+v", got, fallback)
		}
	})
}

func TestListCmdCycleFallback(t *testing.T) {
	ts := setupMockTest(t)
	defer ts.cleanup()

	if err := cmd.SaveReposToCacheForAffiliations("", "owner", []cmd.Repo{
		{Name: "low", Owner: cmd.Owner{Login: "user"}, StargazerCount: 1, IsPrivate: false},
		{Name: "high", Owner: cmd.Owner{Login: "user"}, StargazerCount: 50, IsPrivate: true},
	}); err != nil {
		t.Fatalf("failed to seed owner cache: %v", err)
	}

	stateFile := filepath.Join(t.TempDir(), "state.json")
	initData, _ := json.Marshal(cmd.InteractiveState{Affiliations: "owner", SortBy: "updated"})
	if err := os.WriteFile(stateFile, initData, 0o600); err != nil {
		t.Fatal(err)
	}

	defer func() {
		_ = cmd.ListCmd.Flags().Set("cycle", "")
		_ = cmd.ListCmd.Flags().Set("state-file", "")
	}()

	// --cycle sort sorts by stars (high before low) and persists state
	out, err := captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--state-file", stateFile, "--cycle", "sort"})
		return cmd.ListCmd.Root().Execute()
	})
	if err != nil {
		t.Fatalf("list --cycle sort failed: %v", err)
	}
	lines := strings.Fields(out)
	if len(lines) != 2 || lines[0] != "high" || lines[1] != "low" {
		t.Errorf("expected [high low], got: %v", lines)
	}

	// --cycle type filters to private only (high)
	out, err = captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--state-file", stateFile, "--cycle", "type"})
		return cmd.ListCmd.Root().Execute()
	})
	if err != nil {
		t.Fatalf("list --cycle type failed: %v", err)
	}
	if strings.TrimSpace(out) != "high" {
		t.Errorf("expected only 'high', got: %q", out)
	}

	got := cmd.ReadInteractiveState(stateFile, cmd.InteractiveState{})
	if got.SortBy != "stars" || got.RepoType != "private" {
		t.Errorf("expected persisted sort=stars, type=private, got: %+v", got)
	}
}

func TestListCmdCycleActionWithoutStateFile(t *testing.T) {
	ts := setupMockTest(t)
	defer ts.cleanup()

	defer func() {
		_ = cmd.ListCmd.Flags().Set("cycle-action", "")
		_ = cmd.ListCmd.Flags().Set("sort", "")
	}()

	out, err := captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--sort", "updated", "--cycle-action", "sort"})
		return cmd.ListCmd.Root().Execute()
	})
	if err != nil {
		t.Fatalf("list --cycle-action without state-file failed: %v", err)
	}
	if !strings.Contains(out, "--sort stars") {
		t.Errorf("expected emitted reload command to contain '--sort stars', got: %q", out)
	}
}

func TestLanguageResetOnTypeAndScopeChange(t *testing.T) {
	ts := setupMockTest(t)
	defer ts.cleanup()

	if err := cmd.SaveReposToCacheForAffiliations("", "owner", []cmd.Repo{
		{Name: "go-priv", Owner: cmd.Owner{Login: "user"}, PrimaryLanguage: cmd.Language{Name: "Go"}, IsPrivate: true},
		{Name: "ts-pub", Owner: cmd.Owner{Login: "user"}, PrimaryLanguage: cmd.Language{Name: "TypeScript"}, IsPrivate: false},
	}); err != nil {
		t.Fatalf("failed to seed owner cache: %v", err)
	}
	if err := cmd.SaveReposToCacheForAffiliations("", "all", []cmd.Repo{
		{Name: "go-priv", Owner: cmd.Owner{Login: "user"}, PrimaryLanguage: cmd.Language{Name: "Go"}, IsPrivate: true},
		{Name: "md-org", Owner: cmd.Owner{Login: "org"}, PrimaryLanguage: cmd.Language{Name: "Markdown"}, IsPrivate: false},
	}); err != nil {
		t.Fatalf("failed to seed all cache: %v", err)
	}

	defer func() {
		_ = cmd.ListCmd.Flags().Set("cycle-action", "")
		_ = cmd.ListCmd.Flags().Set("state-file", "")
	}()

	runCycle := func(initial cmd.InteractiveState, field string) cmd.InteractiveState {
		t.Helper()
		sf := filepath.Join(t.TempDir(), "state.json")
		data, _ := json.Marshal(initial)
		if err := os.WriteFile(sf, data, 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := captureStdout(t, func() error {
			cmd.ListCmd.Root().SetArgs([]string{"list", "--state-file", sf, "--cycle-action", field})
			return cmd.ListCmd.Root().Execute()
		})
		if err != nil {
			t.Fatalf("cycle-action %s failed: %v", field, err)
		}
		return cmd.ReadInteractiveState(sf, initial)
	}

	t.Run("keeps language when matching repos exist on type change", func(t *testing.T) {
		got := runCycle(cmd.InteractiveState{Affiliations: "owner", SortBy: "updated", Language: "Go"}, "type")
		if got.RepoType != "private" || got.Language != "Go" {
			t.Errorf("expected type=private and language=Go kept, got %+v", got)
		}
	})

	t.Run("resets language when no matching repos exist on type change", func(t *testing.T) {
		got := runCycle(cmd.InteractiveState{Affiliations: "owner", SortBy: "updated", Language: "TypeScript"}, "type")
		if got.RepoType != "private" || got.Language != "" {
			t.Errorf("expected type=private and language reset to empty, got %+v", got)
		}
	})

	t.Run("keeps language when matching repos exist on scope change", func(t *testing.T) {
		got := runCycle(cmd.InteractiveState{Affiliations: "all", SortBy: "updated", Language: "Go"}, "scope")
		if got.Affiliations != "owner" || got.Language != "Go" {
			t.Errorf("expected scope=owner and language=Go kept, got %+v", got)
		}
	})

	t.Run("resets language when no matching repos exist on scope change", func(t *testing.T) {
		got := runCycle(cmd.InteractiveState{Affiliations: "all", SortBy: "updated", Language: "Markdown"}, "scope")
		if got.Affiliations != "owner" || got.Language != "" {
			t.Errorf("expected scope=owner and language reset to empty, got %+v", got)
		}
	})
}
