package cmd_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/2KAbhishek/gh-repo-man/cmd"
)

func TestIsFzfVersionAtLeast(t *testing.T) {
	tests := []struct {
		name     string
		output   string
		minMajor int
		minMinor int
		want     bool
	}{
		{"empty", "", 0, 36, false},
		{"malformed", "not-a-version", 0, 36, false},
		{"single component", "1", 0, 36, false},
		{"below reload-sync", "0.35.1 (abcd)", 0, 36, false},
		{"exact reload-sync", "0.36.0 (abcd)", 0, 36, true},
		{"below transform", "0.44.9", 0, 45, false},
		{"exact transform", "0.45.0", 0, 45, true},
		{"below preview-label", "0.34.9", 0, 35, false},
		{"exact preview-label", "0.35.0", 0, 35, true},
		{"below highlight", "0.51.9", 0, 52, false},
		{"exact highlight", "0.52.0", 0, 52, true},
		{"exact ghost", "0.61.0 (xyz)", 0, 61, true},
		{"below ghost", "0.60.3", 0, 61, false},
		{"exact footer", "0.63.0", 0, 63, true},
		{"exact click-footer", "0.65.0", 0, 65, true},
		{"exact id-nth", "0.71.0", 0, 71, true},
		{"below footer-border-inline", "0.71.9", 0, 72, false},
		{"exact footer-border-inline", "0.72.0", 0, 72, true},
		{"below preview2", "0.76.9", 0, 77, false},
		{"exact preview2", "0.77.0 (d93e5f50)", 0, 77, true},
		{"v prefix", "v0.77.0", 0, 77, true},
		{"higher major", "1.0.0", 0, 77, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cmd.IsFzfVersionAtLeast(tt.output, tt.minMajor, tt.minMinor); got != tt.want {
				t.Errorf("IsFzfVersionAtLeast(%q, %d, %d) = %v, want %v", tt.output, tt.minMajor, tt.minMinor, got, tt.want)
			}
		})
	}
}

func TestDetectFzfCapabilities(t *testing.T) {
	old := cmd.DetectFzfCapabilities("0.30.0")
	if old.PreviewLabel || old.ReloadSync || old.Transform || old.Highlight || old.Ghost || old.Footer || old.ClickFooter || old.IDNth || old.FooterBorderInline || old.Preview2 {
		t.Errorf("expected no capabilities for 0.30.0, got %+v", old)
	}

	mid := cmd.DetectFzfCapabilities("0.64.0")
	if !mid.PreviewLabel || !mid.ReloadSync || !mid.Transform || !mid.Highlight || !mid.Ghost || !mid.Footer {
		t.Errorf("expected preview-label..footer for 0.64.0, got %+v", mid)
	}
	if mid.ClickFooter || mid.IDNth || mid.FooterBorderInline || mid.Preview2 {
		t.Errorf("did not expect click-footer..preview2 for 0.64.0, got %+v", mid)
	}

	latest := cmd.DetectFzfCapabilities("0.77.0 (d93e5f50)")
	if !latest.PreviewLabel || !latest.ReloadSync || !latest.Transform || !latest.Highlight || !latest.Ghost || !latest.Footer || !latest.ClickFooter || !latest.IDNth || !latest.FooterBorderInline || !latest.Preview2 {
		t.Errorf("expected all capabilities for 0.77.0, got %+v", latest)
	}
}

func TestHasFzfColorConfig(t *testing.T) {
	tmpDir := t.TempDir()

	optsWithColor := filepath.Join(tmpDir, "with-color.opts")
	if err := os.WriteFile(optsWithColor, []byte("--height=40%\n--color=bg+:235\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	optsCommentedColor := filepath.Join(tmpDir, "commented.opts")
	if err := os.WriteFile(optsCommentedColor, []byte("# --color=dark\n--layout=reverse\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		opts string
		file string
		want bool
	}{
		{"neither configured", "", "", false},
		{"env opts with color", "--layout=reverse --color=fg:white", "", true},
		{"env opts without color", "--layout=reverse --border", "", false},
		{"file with color", "", optsWithColor, true},
		{"file with commented color", "", optsCommentedColor, false},
		{"missing file", "", filepath.Join(tmpDir, "does-not-exist"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cmd.HasFzfColorConfig(tt.opts, tt.file); got != tt.want {
				t.Errorf("HasFzfColorConfig(%q, %q) = %v, want %v", tt.opts, tt.file, got, tt.want)
			}
		})
	}
}

func TestBuildInteractiveStateHeaderAndFooter(t *testing.T) {
	state := cmd.InteractiveState{Affiliations: "owner", SortBy: "updated", Language: "", RepoType: ""}

	if got, want := cmd.BuildInteractiveStateHeader("", state), "owner · updated · l:all · t:all"; got != want {
		t.Errorf("BuildInteractiveStateHeader(current) = %q, want %q", got, want)
	}
	if got, want := cmd.BuildInteractiveStateHeader("torvalds", cmd.InteractiveState{SortBy: "stars", Language: "C", RepoType: "private"}), "stars · l:C · t:private"; got != want {
		t.Errorf("BuildInteractiveStateHeader(other) = %q, want %q", got, want)
	}

	if got, want := cmd.BuildInteractiveFooter("", true), "o:scope s:sort l:lang x:type r:reload v:readme"; got != want {
		t.Errorf("BuildInteractiveFooter(current, readme) = %q, want %q", got, want)
	}
	if got, want := cmd.BuildInteractiveFooter("", false), "o:scope s:sort l:lang x:type r:reload"; got != want {
		t.Errorf("BuildInteractiveFooter(current, no readme) = %q, want %q", got, want)
	}
	if got, want := cmd.BuildInteractiveFooter("torvalds", true), "s:sort l:lang x:type r:reload v:readme"; got != want {
		t.Errorf("BuildInteractiveFooter(other, readme) = %q, want %q", got, want)
	}
}

func TestResolveClickFooterAction(t *testing.T) {
	tests := []struct {
		name          string
		user          string
		includeReadme bool
		word          string
		column        string
		want          string
	}{
		{"word o:scope", "", true, "o:scope", "", "trigger(ctrl-o)"},
		{"word s:sort", "", true, "s:sort", "", "trigger(ctrl-s)"},
		{"word l:lang", "", true, "l:lang", "", "trigger(ctrl-l)"},
		{"word x:type", "", true, "x:type", "", "trigger(ctrl-x)"},
		{"word r:reload", "", true, "r:reload", "", "trigger(ctrl-r)"},
		{"word v:readme", "", true, "v:readme", "", "trigger(ctrl-v)"},
		{"v:readme ignored without preview2", "", false, "v:readme", "", ""},
		{"o:scope ignored for other user", "torvalds", true, "o:scope", "", ""},
		{"column o:scope", "", true, "", "3", "trigger(ctrl-o)"},
		{"column space gap", "", true, "", "8", ""},
		{"column s:sort", "", true, "", "9", "trigger(ctrl-s)"},
		{"column l:lang", "", true, "", "18", "trigger(ctrl-l)"},
		{"column x:type", "", true, "", "25", "trigger(ctrl-x)"},
		{"column r:reload", "", true, "", "33", "trigger(ctrl-r)"},
		{"column v:readme", "", true, "", "42", "trigger(ctrl-v)"},
		{"column beyond end", "", true, "", "99", ""},
		{"other user column s:sort", "torvalds", true, "", "1", "trigger(ctrl-s)"},
		{"invalid column", "", true, "", "abc", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cmd.ResolveClickFooterAction(tt.user, tt.includeReadme, tt.word, tt.column); got != tt.want {
				t.Errorf("ResolveClickFooterAction(%q, %v, %q, %q) = %q, want %q",
					tt.user, tt.includeReadme, tt.word, tt.column, got, tt.want)
			}
		})
	}
}

func TestBuildFzfArgs(t *testing.T) {
	state := cmd.InteractiveState{Affiliations: "owner", SortBy: "updated"}

	t.Run("fzf 0.77 without user color config", func(t *testing.T) {
		caps := cmd.DetectFzfCapabilities("0.77.0")
		args := cmd.BuildFzfArgs("", state, "/tmp/state.json", caps, false)
		joined := strings.Join(args, "\n")

		wants := []string{
			"--multi",
			"--highlight-line",
			"--color=hl:reverse,hl+:bold:reverse,selected-hl:reverse",
			"--ghost=Filter repositories...",
			"--track",
			"--id-nth=1",
			"--header\nowner · updated · l:all · t:all",
			"--footer\no:scope s:sort l:lang x:type r:reload v:readme",
			"--footer-border=inline",
			"--preview-label=  Metadata ",
			"focus:bg-transform-preview-label:",
			"click-footer:transform:",
			"--click-footer",
			"--readme-hint",
			"--preview2\n",
			"--readme",
			"--preview2-window=35%:wrap:border-top",
			"--preview2-label= 󰈙 README ",
			"ctrl-v:toggle-preview2",
			"ctrl-r:reload-sync(",
			"--reload-sync",
			"--split-footer",
		}
		for _, w := range wants {
			if !strings.Contains(joined, w) {
				t.Errorf("expected fzf args to contain %q, got:\n%s", w, joined)
			}
		}
	})

	t.Run("respects existing user color config", func(t *testing.T) {
		caps := cmd.DetectFzfCapabilities("0.77.0")
		args := cmd.BuildFzfArgs("", state, "/tmp/state.json", caps, true)
		joined := strings.Join(args, "\n")
		if strings.Contains(joined, "--color=") {
			t.Errorf("expected --color= to be omitted when user configures colors, got:\n%s", joined)
		}
	})

	t.Run("older fzf 0.30 falls back cleanly", func(t *testing.T) {
		caps := cmd.DetectFzfCapabilities("0.30.0")
		args := cmd.BuildFzfArgs("", state, "/tmp/state.json", caps, false)
		joined := strings.Join(args, "\n")

		if !strings.Contains(joined, "--color=hl:reverse,hl+:bold:reverse") {
			t.Errorf("expected legacy color flag on 0.30.0, got:\n%s", joined)
		}
		if strings.Contains(joined, "selected-hl") {
			t.Errorf("did not expect selected-hl on 0.30.0, got:\n%s", joined)
		}
		for _, unwanted := range []string{"--highlight-line", "--ghost=", "--footer", "--track", "--id-nth=", "--preview2", "reload-sync", "ctrl-v:toggle-preview2"} {
			if strings.Contains(joined, unwanted) {
				t.Errorf("did not expect %q on 0.30.0, got:\n%s", unwanted, joined)
			}
		}
		if !strings.Contains(joined, "ctrl-r:reload(") {
			t.Errorf("expected ctrl-r:reload( on 0.30.0, got:\n%s", joined)
		}
	})

	t.Run("fzf 0.68 uses --footer-border=line instead of inline", func(t *testing.T) {
		caps := cmd.DetectFzfCapabilities("0.68.0")
		args := cmd.BuildFzfArgs("", state, "/tmp/state.json", caps, false)
		joined := strings.Join(args, "\n")

		if !strings.Contains(joined, "--footer-border=line") {
			t.Errorf("expected --footer-border=line on 0.68.0, got:\n%s", joined)
		}
		if strings.Contains(joined, "--footer-border=inline") {
			t.Errorf("did not expect --footer-border=inline on 0.68.0, got:\n%s", joined)
		}
		if strings.Contains(joined, "--preview2") || strings.Contains(joined, "--id-nth=") {
			t.Errorf("did not expect preview2 or id-nth on 0.68.0, got:\n%s", joined)
		}
	})
}

func TestXDGCacheDir(t *testing.T) {
	xdgDir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", xdgDir)

	cacheDir, err := cmd.GetCacheDir()
	if err != nil {
		t.Fatalf("GetCacheDir() failed: %v", err)
	}
	want := filepath.Join(xdgDir, "gh-repo-man")
	if cacheDir != want {
		t.Errorf("GetCacheDir() = %q, want %q", cacheDir, want)
	}
	if _, err := os.Stat(filepath.Join(want, "readmes")); err != nil {
		t.Errorf("expected readmes dir under XDG_CACHE_HOME: %v", err)
	}
}

func TestReadmePreviewCacheTTL(t *testing.T) {
	ts := setupMockTest(t)
	defer ts.cleanup()

	t.Run("default TTL is 1h when config empty or invalid", func(t *testing.T) {
		cmd.SetConfig(cmd.Config{})
		if got := cmd.ResolveReadmePreviewTTL(); got != time.Hour {
			t.Errorf("ResolveReadmePreviewTTL() = %v, want 1h", got)
		}
		cmd.SetConfig(cmd.Config{Performance: cmd.PerformanceConfig{Cache: cmd.CacheConfig{Readme: "bad"}}})
		if got := cmd.ResolveReadmePreviewTTL(); got != time.Hour {
			t.Errorf("ResolveReadmePreviewTTL(invalid) = %v, want 1h", got)
		}
		cmd.SetConfig(cmd.Config{Performance: cmd.PerformanceConfig{Cache: cmd.CacheConfig{Readme: "30m"}}})
		if got := cmd.ResolveReadmePreviewTTL(); got != 30*time.Minute {
			t.Errorf("ResolveReadmePreviewTTL(30m) = %v, want 30m", got)
		}
	})

	t.Run("fresh cache avoids refetch", func(t *testing.T) {
		if err := cmd.SaveReadmeToCache("user", "repo1", "cached readme"); err != nil {
			t.Fatal(err)
		}
		origExec := cmd.ExecCommand
		cmd.ExecCommand = func(name string, args ...string) *exec.Cmd {
			t.Fatalf("unexpected gh call for fresh cached README: %s %v", name, args)
			return nil
		}
		defer func() { cmd.ExecCommand = origExec }()

		got, err := cmd.GetReadmeWithTTL("user/repo1", time.Hour, true)
		if err != nil {
			t.Fatalf("GetReadmeWithTTL failed: %v", err)
		}
		if got != "cached readme" {
			t.Errorf("got %q, want %q", got, "cached readme")
		}
	})

	t.Run("expired cache refreshes synchronously", func(t *testing.T) {
		if err := cmd.SaveReadmeToCache("user", "repo1", "stale readme"); err != nil {
			t.Fatal(err)
		}
		cacheDir, err := cmd.GetCacheDir()
		if err != nil {
			t.Fatal(err)
		}
		readmePath := filepath.Join(cacheDir, "readmes", "user_repo1.md")
		oldTime := time.Now().Add(-2 * time.Hour)
		if err := os.Chtimes(readmePath, oldTime, oldTime); err != nil {
			t.Fatal(err)
		}

		got, err := cmd.GetReadmeWithTTL("user/repo1", time.Hour, true)
		if err != nil {
			t.Fatalf("GetReadmeWithTTL refresh failed: %v", err)
		}
		if !strings.Contains(got, "# Repo1 Readme") {
			t.Errorf("expected refreshed README content, got %q", got)
		}
	})

	t.Run("expired cache falls back to stale on error", func(t *testing.T) {
		if err := cmd.SaveReadmeToCache("user", "repo1", "stale offline readme"); err != nil {
			t.Fatal(err)
		}
		cacheDir, err := cmd.GetCacheDir()
		if err != nil {
			t.Fatal(err)
		}
		readmePath := filepath.Join(cacheDir, "readmes", "user_repo1.md")
		oldTime := time.Now().Add(-2 * time.Hour)
		if err := os.Chtimes(readmePath, oldTime, oldTime); err != nil {
			t.Fatal(err)
		}

		origExec := cmd.ExecCommand
		cmd.ExecCommand = func(name string, args ...string) *exec.Cmd {
			return exec.Command("sh", "-c", "echo network error >&2; exit 1")
		}
		defer func() { cmd.ExecCommand = origExec }()

		got, err := cmd.GetReadmeWithTTL("user/repo1", time.Hour, true)
		if err != nil {
			t.Fatalf("expected stale fallback without error, got %v", err)
		}
		if got != "stale offline readme" {
			t.Errorf("got %q, want %q", got, "stale offline readme")
		}
	})

	t.Run("missing readme renders clean message", func(t *testing.T) {
		rendered := cmd.RenderReadmePreview("user/nonexistent")
		if rendered != "No README found for user/nonexistent.\n" {
			t.Errorf("unexpected missing readme message: %q", rendered)
		}
	})
}

func TestListCmdClickFooterAndSplitFlags(t *testing.T) {
	ts := setupMockTest(t)
	defer ts.cleanup()

	if err := cmd.SaveReposToCacheForAffiliations("", "owner", []cmd.Repo{
		{Name: "repo1", Owner: cmd.Owner{Login: "user"}, PrimaryLanguage: cmd.Language{Name: "Go"}},
	}); err != nil {
		t.Fatal(err)
	}

	stateFile := filepath.Join(t.TempDir(), "state.json")
	initData, _ := json.Marshal(cmd.InteractiveState{Affiliations: "owner", SortBy: "updated"})
	if err := os.WriteFile(stateFile, initData, 0o600); err != nil {
		t.Fatal(err)
	}

	defer func() {
		_ = cmd.ListCmd.Flags().Set("click-footer", "false")
		_ = cmd.ListCmd.Flags().Set("readme-hint", "false")
		_ = cmd.ListCmd.Flags().Set("reload-sync", "false")
		_ = cmd.ListCmd.Flags().Set("split-footer", "false")
		_ = cmd.ListCmd.Flags().Set("cycle-action", "")
		_ = cmd.ListCmd.Flags().Set("state-file", "")
		_ = cmd.PreviewCmd.Flags().Set("readme", "false")
		_ = cmd.PreviewCmd.Flags().Set("state-file", "")
	}()

	t.Setenv("FZF_CLICK_FOOTER_WORD", "v:readme")
	out, err := captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--click-footer", "--readme-hint"})
		return cmd.ListCmd.Root().Execute()
	})
	if err != nil {
		t.Fatalf("list --click-footer failed: %v", err)
	}
	if out != "trigger(ctrl-v)" {
		t.Errorf("list --click-footer = %q, want %q", out, "trigger(ctrl-v)")
	}
	_ = cmd.ListCmd.Flags().Set("click-footer", "false")
	_ = cmd.ListCmd.Flags().Set("readme-hint", "false")

	out, err = captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--state-file", stateFile, "--cycle-action", "sort", "--reload-sync", "--split-footer"})
		return cmd.ListCmd.Root().Execute()
	})
	if err != nil {
		t.Fatalf("list --reload-sync --split-footer failed: %v", err)
	}
	if !strings.HasPrefix(out, "reload-sync(") {
		t.Errorf("expected reload-sync prefix, got %q", out)
	}
	if !strings.Contains(out, "change-header(owner · stars · l:all · t:all)") {
		t.Errorf("expected state-only change-header, got %q", out)
	}
	if strings.Contains(out, "| Ctrl:") {
		t.Errorf("expected split-footer header to omit key hints, got %q", out)
	}

	previewOut, err := captureStdout(t, func() error {
		cmd.PreviewCmd.Root().SetArgs([]string{"preview", "repo1", "--state-file", stateFile, "--readme"})
		return cmd.PreviewCmd.Root().Execute()
	})
	if err != nil {
		t.Fatalf("preview --readme failed: %v", err)
	}
	if !strings.Contains(previewOut, "Repo1 Readme") {
		t.Errorf("expected README preview content, got %q", previewOut)
	}
}
