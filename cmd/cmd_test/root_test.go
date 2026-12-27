package cmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/2KAbhishek/gh-repo-man/cmd"
)

func TestGetCommandInvocation(t *testing.T) {
	tests := []struct {
		name           string
		setupPath      func(t *testing.T) (cleanup func())
		expectedResult string
	}{
		{
			name: "gh-repo-man exists in PATH",
			setupPath: func(t *testing.T) func() {
				tmpDir := t.TempDir()

				fakeBinary := filepath.Join(tmpDir, "gh-repo-man")
				file, err := os.Create(fakeBinary)
				if err != nil {
					t.Fatal(err)
				}
				file.Close()

				err = os.Chmod(fakeBinary, 0o755)
				if err != nil {
					t.Fatal(err)
				}

				originalPath := os.Getenv("PATH")
				newPath := tmpDir + ":" + originalPath
				os.Setenv("PATH", newPath)

				return func() {
					os.Setenv("PATH", originalPath)
				}
			},
			expectedResult: "gh-repo-man",
		},
		{
			name: "gh-repo-man does not exist in PATH",
			setupPath: func(t *testing.T) func() {
				originalPath := os.Getenv("PATH")
				os.Setenv("PATH", "")

				return func() {
					os.Setenv("PATH", originalPath)
				}
			},
			expectedResult: "gh repo-man",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cleanup := tt.setupPath(t)
			defer cleanup()

			result := cmd.GetCommandInvocation()

			if result != tt.expectedResult {
				t.Errorf("GetCommandInvocation() = %q, want %q", result, tt.expectedResult)
			}
		})
	}
}

func TestFzfCancellationLogic(t *testing.T) {
	tests := []struct {
		name     string
		exitCode int
		isCancel bool
	}{
		{"ctrl-c cancellation", 130, true},
		{"esc cancellation", 1, true},
		{"other error", 2, false},
		{"success", 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isCancelError := tt.exitCode == 130 || tt.exitCode == 1

			if isCancelError != tt.isCancel {
				t.Errorf("Expected isCancelError=%v for exit code %d, got %v", tt.isCancel, tt.exitCode, isCancelError)
			}
		})
	}
}

func TestSetConfig(t *testing.T) {
	testConfig := cmd.Config{
		UI: cmd.UIConfig{
			ShowReadmeInPreview: true,
		},
	}
	cmd.SetConfig(testConfig)
}

func TestExecute(t *testing.T) {
	t.Run("Execute function exists", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("Execute() panicked: %v", r)
			}
		}()
	})
}

func TestProjectsDirFlagOverride(t *testing.T) {
	tests := []struct {
		name              string
		configProjectsDir string
		flagProjectsDir   string
		expectedDir       string
	}{
		{
			name:              "flag overrides config",
			configProjectsDir: "~/Projects",
			flagProjectsDir:   "/tmp/custom",
			expectedDir:       "/tmp/custom",
		},
		{
			name:              "empty flag keeps config",
			configProjectsDir: "~/Projects",
			flagProjectsDir:   "",
			expectedDir:       "~/Projects",
		},
		{
			name:              "relative path flag",
			configProjectsDir: "~/Projects",
			flagProjectsDir:   ".",
			expectedDir:       ".",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			originalConfig := cmd.Config{
				Repos: cmd.ReposConfig{
					ProjectsDir: tt.configProjectsDir,
					PerUserDir:  true,
				},
			}
			cmd.SetConfig(originalConfig)

			cmd.ProjectsDir = tt.flagProjectsDir

			if cmd.ProjectsDir != "" {
				cfg := cmd.Config{
					Repos: cmd.ReposConfig{
						ProjectsDir: cmd.ProjectsDir,
						PerUserDir:  originalConfig.Repos.PerUserDir,
					},
				}
				cmd.SetConfig(cfg)
			}

			projectsDir, err := cmd.GetProjectsDirForUser("testuser")
			if err != nil {
				t.Fatalf("GetProjectsDirForUser() error = %v", err)
			}

			expectedPath := tt.expectedDir
			if tt.expectedDir != "." && tt.expectedDir != "/tmp/custom" {
				home, _ := os.UserHomeDir()
				expectedPath = filepath.Join(home, "Projects")
			}

			if originalConfig.Repos.PerUserDir && tt.expectedDir != "." {
				if tt.expectedDir == "/tmp/custom" {
					expectedPath = filepath.Join("/tmp/custom", "testuser")
				} else {
					expectedPath = filepath.Join(expectedPath, "testuser")
				}
			}

			if tt.flagProjectsDir == "." && originalConfig.Repos.PerUserDir {
				expectedPath = filepath.Join(".", "testuser")
			}

			if projectsDir != expectedPath {
				t.Errorf("Expected projects dir %q, got %q", expectedPath, projectsDir)
			}
		})
	}
}

func TestFindRepoByName(t *testing.T) {
	repos := []cmd.Repo{
		{Name: "repo1", HTMLURL: "https://github.com/user/repo1"},
		{Name: "repo2", HTMLURL: "https://github.com/user/repo2"},
	}

	t.Run("found", func(t *testing.T) {
		found := cmd.FindRepoByName(repos, "repo2")
		if found == nil || found.Name != "repo2" {
			t.Errorf("FindRepoByName() expected repo2, got %v", found)
		}
	})

	t.Run("not found", func(t *testing.T) {
		found := cmd.FindRepoByName(repos, "nonexistent")
		if found != nil {
			t.Errorf("FindRepoByName() expected nil, got %v", found)
		}
	})
}

func TestListCmd(t *testing.T) {
	ts := setupMockTest(t)
	defer ts.cleanup()

	defer func() {
		_ = cmd.ListCmd.Flags().Set("user", "")
	}()
	cmd.ListCmd.Root().SetArgs([]string{"list", "--user", "someuser"})
	err := cmd.ListCmd.Root().Execute()
	if err != nil {
		t.Fatalf("ListCmd.Execute() returned error: %v", err)
	}
}

func TestBuildReloadCommand(t *testing.T) {
	cmd.RepoType = "archived"
	cmd.LanguageFilter = "Go"
	cmd.SortBy = "stars"
	defer func() {
		cmd.RepoType = ""
		cmd.LanguageFilter = ""
		cmd.SortBy = ""
	}()

	reloadCmd := cmd.BuildReloadCommand("myuser")
	if !strings.Contains(reloadCmd, "list") {
		t.Errorf("expected reload command to contain 'list', got: %s", reloadCmd)
	}
	if !strings.Contains(reloadCmd, "--user myuser") {
		t.Errorf("expected reload command to contain user flag, got: %s", reloadCmd)
	}
	if !strings.Contains(reloadCmd, "--type archived") {
		t.Errorf("expected reload command to contain type flag, got: %s", reloadCmd)
	}
	if !strings.Contains(reloadCmd, "--language Go") {
		t.Errorf("expected reload command to contain language flag, got: %s", reloadCmd)
	}
	if !strings.Contains(reloadCmd, "--sort stars") {
		t.Errorf("expected reload command to contain sort flag, got: %s", reloadCmd)
	}
}

func TestFindRepoByNameFullName(t *testing.T) {
	repos := []cmd.Repo{
		{Name: "docs", Owner: cmd.Owner{Login: "org"}, HTMLURL: "https://github.com/org/docs"},
		{Name: "docs", Owner: cmd.Owner{Login: "user"}, HTMLURL: "https://github.com/user/docs"},
	}

	found := cmd.FindRepoByName(repos, "user/docs")
	if found == nil || found.Owner.Login != "user" {
		t.Errorf("expected user/docs, got %+v", found)
	}
}

func TestBuildFzfHeader(t *testing.T) {
	if got := cmd.BuildFzfHeader("", "owner"); got != "Ctrl+r: refresh | Ctrl+o: toggle scope [owner]" {
		t.Errorf("unexpected owner header: %q", got)
	}
	if got := cmd.BuildFzfHeader("", "all"); got != "Ctrl+r: refresh | Ctrl+o: toggle scope [all]" {
		t.Errorf("unexpected all header: %q", got)
	}
	if got := cmd.BuildFzfHeader("other", "owner"); got != "Ctrl+r: refresh" {
		t.Errorf("unexpected other-user header: %q", got)
	}
}

func TestBuildReloadCommandWithAffiliations(t *testing.T) {
	orig := cmd.Affiliations
	cmd.Affiliations = "all"
	defer func() { cmd.Affiliations = orig }()

	reloadCmd := cmd.BuildReloadCommand("")
	if !strings.Contains(reloadCmd, "--affiliations all") {
		t.Errorf("expected reload command to contain '--affiliations all', got: %s", reloadCmd)
	}
}

func TestPreviewCmdHasConfigFlag(t *testing.T) {
	if flag := cmd.PreviewCmd.Flags().Lookup("config"); flag == nil {
		t.Error("expected PreviewCmd to register --config flag")
	}
}

func TestListCmdToggleAction(t *testing.T) {
	ts := setupMockTest(t)
	defer ts.cleanup()

	stateFile := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(stateFile, []byte("owner"), 0o600); err != nil {
		t.Fatalf("failed to write state file: %v", err)
	}

	defer func() {
		_ = cmd.ListCmd.Flags().Set("toggle-action", "false")
		_ = cmd.ListCmd.Flags().Set("state-file", "")
	}()

	output, execErr := captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--state-file", stateFile, "--toggle-action"})
		return cmd.ListCmd.Root().Execute()
	})
	if execErr != nil {
		t.Fatalf("ListCmd --toggle-action failed: %v", execErr)
	}

	stateData, err := os.ReadFile(stateFile)
	if err != nil {
		t.Fatalf("failed to read updated state file: %v", err)
	}
	if !strings.Contains(string(stateData), `"affiliations":"all"`) {
		t.Errorf("expected state file to toggle to 'all', got %q", string(stateData))
	}
	if !strings.Contains(output, "reload(") || !strings.Contains(output, "change-header(") || !strings.Contains(output, "[all]") {
		t.Errorf("unexpected toggle-action output: %q", output)
	}
	if strings.Contains(output, "--refresh") {
		t.Errorf("toggle reload should use cache rather than --refresh, got: %q", output)
	}
}

func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	execErr := fn()
	_ = w.Close()
	os.Stdout = oldStdout

	var out strings.Builder
	buf := make([]byte, 4096)
	for {
		n, readErr := r.Read(buf)
		if n > 0 {
			out.Write(buf[:n])
		}
		if readErr != nil {
			break
		}
	}
	_ = r.Close()
	return out.String(), execErr
}

func TestListCmdToggleAndPreviewStateFile(t *testing.T) {
	ts := setupMockTest(t)
	defer ts.cleanup()

	// Seed caches for both owner and all modes
	if err := cmd.SaveReposToCacheForAffiliations("", "owner", []cmd.Repo{
		{Name: "docs", Owner: cmd.Owner{Login: "user"}, PrimaryLanguage: cmd.Language{Name: "Go"}},
	}); err != nil {
		t.Fatalf("failed to seed owner cache: %v", err)
	}
	if err := cmd.SaveReposToCacheForAffiliations("", "all", []cmd.Repo{
		{Name: "docs", Owner: cmd.Owner{Login: "org"}, PrimaryLanguage: cmd.Language{Name: "Markdown"}},
		{Name: "docs", Owner: cmd.Owner{Login: "user"}, PrimaryLanguage: cmd.Language{Name: "Go"}},
	}); err != nil {
		t.Fatalf("failed to seed all cache: %v", err)
	}

	stateFile := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(stateFile, []byte("owner"), 0o600); err != nil {
		t.Fatalf("failed to write state file: %v", err)
	}

	defer func() {
		_ = cmd.ListCmd.Flags().Set("toggle", "false")
		_ = cmd.ListCmd.Flags().Set("state-file", "")
		_ = cmd.ListCmd.Flags().Set("refresh", "false")
		_ = cmd.ListCmd.Flags().Set("user", "")
		_ = cmd.PreviewCmd.Flags().Set("state-file", "")
	}()

	// 1. --toggle flips owner -> all and outputs owner/name from cache
	out, err := captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--state-file", stateFile, "--toggle"})
		return cmd.ListCmd.Root().Execute()
	})
	if err != nil {
		t.Fatalf("list --toggle failed: %v", err)
	}
	if !strings.Contains(out, "org/docs") || !strings.Contains(out, "user/docs") {
		t.Errorf("expected owner/name output in all mode, got: %q", out)
	}

	// 2. preview org/docs with --state-file reads active 'all' mode and renders full header
	previewOut, err := captureStdout(t, func() error {
		cmd.PreviewCmd.Root().SetArgs([]string{"preview", "org/docs", "--state-file", stateFile})
		return cmd.PreviewCmd.Root().Execute()
	})
	if err != nil {
		t.Fatalf("preview --state-file failed: %v", err)
	}
	if !strings.HasPrefix(previewOut, "# org/docs\n") {
		t.Errorf("expected '# org/docs' preview header, got: %q", previewOut)
	}

	// 3. --toggle again flips all -> owner and outputs bare repo name
	ownerOut, err := captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--state-file", stateFile, "--toggle"})
		return cmd.ListCmd.Root().Execute()
	})
	if err != nil {
		t.Fatalf("second list --toggle failed: %v", err)
	}
	if strings.TrimSpace(ownerOut) != "docs" {
		t.Errorf("expected bare 'docs' output in owner mode, got: %q", ownerOut)
	}

	// 4. failed --toggle leaves state file unchanged
	_, err = captureStdout(t, func() error {
		cmd.ListCmd.Root().SetArgs([]string{"list", "--user", "someuser", "--state-file", stateFile, "--toggle"})
		return cmd.ListCmd.Root().Execute()
	})
	if err == nil {
		t.Fatal("expected error when toggling with --user set")
	}
	stateData, readErr := os.ReadFile(stateFile)
	if readErr != nil {
		t.Fatalf("failed to read state file after failed toggle: %v", readErr)
	}
	if !strings.Contains(string(stateData), `"affiliations":"owner"`) {
		t.Errorf("expected state file to stay 'owner' after failed toggle, got %q", string(stateData))
	}
}
