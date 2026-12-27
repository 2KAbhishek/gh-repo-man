package cmd_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/2KAbhishek/gh-repo-man/cmd"
)

func TestLoadConfig_Default(t *testing.T) {
	cfg := cmd.LoadConfig("/tmp/does-not-exist-xyz.yml")
	if cfg.UI.ShowReadmeInPreview != false {
		t.Errorf("expected default ShowReadmeInPreview=false, got %v", cfg.UI.ShowReadmeInPreview)
	}
}

func TestLoadConfig_True(t *testing.T) {
	configFile := createTempConfigFile(t, cmd.Config{UI: cmd.UIConfig{ShowReadmeInPreview: true}})
	loaded := cmd.LoadConfig(configFile)
	if loaded.UI.ShowReadmeInPreview != true {
		t.Errorf("expected ShowReadmeInPreview=true, got %v", loaded.UI.ShowReadmeInPreview)
	}
}

func TestLoadConfig_False(t *testing.T) {
	configFile := createTempConfigFile(t, cmd.Config{UI: cmd.UIConfig{ShowReadmeInPreview: false}})
	loaded := cmd.LoadConfig(configFile)
	if loaded.UI.ShowReadmeInPreview != false {
		t.Errorf("expected ShowReadmeInPreview=false, got %v", loaded.UI.ShowReadmeInPreview)
	}
}

func TestLoadConfigWithInvalidYAML(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "invalid-config.yml")

	invalidYAML := "ui:\n  show_readme_in_preview: true\ninvalid_yaml: [\n"
	err := os.WriteFile(configPath, []byte(invalidYAML), 0o644)
	if err != nil {
		t.Fatalf("Failed to create invalid config file: %v", err)
	}

	config := cmd.LoadConfig(configPath)
	if config.UI.ShowReadmeInPreview != false {
		t.Errorf("LoadConfig with invalid YAML should return default ShowReadmeInPreview=false, got %v", config.UI.ShowReadmeInPreview)
	}
}

func TestLoadConfigWithTildePath(t *testing.T) {
	env := setupTempHome(t)
	defer env.cleanup()

	configContent := "ui:\n  show_readme_in_preview: true\n"
	configPath := filepath.Join(env.tmpDir, "test-config.yml")
	err := os.WriteFile(configPath, []byte(configContent), 0o644)
	if err != nil {
		t.Fatalf("Failed to create test config file: %v", err)
	}

	config := cmd.LoadConfig("~/test-config.yml")
	if config.UI.ShowReadmeInPreview != true {
		t.Errorf("LoadConfig with tilde path should load ShowReadmeInPreview=true, got %v", config.UI.ShowReadmeInPreview)
	}
}

func TestProjectsDir(t *testing.T) {
	env := setupTempHome(t)
	defer env.cleanup()

	t.Run("default projects directory without per-user dir", func(t *testing.T) {
		config := cmd.Config{
			Repos: cmd.ReposConfig{
				ProjectsDir: "~/Projects",
				PerUserDir:  false,
			},
		}
		cmd.SetConfig(config)

		projectsDir, err := cmd.GetProjectsDirForUser("testuser")
		if err != nil {
			t.Fatalf("GetProjectsDirForUser() returned error: %v", err)
		}

		expectedDir := filepath.Join(env.tmpDir, "Projects")
		if projectsDir != expectedDir {
			t.Errorf("GetProjectsDirForUser() = %v, want %v", projectsDir, expectedDir)
		}
	})

	t.Run("custom projects directory without per-user dir", func(t *testing.T) {
		config := cmd.Config{
			Repos: cmd.ReposConfig{
				ProjectsDir: "~/code",
				PerUserDir:  false,
			},
		}
		cmd.SetConfig(config)

		projectsDir, err := cmd.GetProjectsDirForUser("testuser")
		if err != nil {
			t.Fatalf("GetProjectsDirForUser() returned error: %v", err)
		}

		expectedDir := filepath.Join(env.tmpDir, "code")
		if projectsDir != expectedDir {
			t.Errorf("GetProjectsDirForUser() = %v, want %v", projectsDir, expectedDir)
		}
	})

	t.Run("absolute path projects directory", func(t *testing.T) {
		absPath := filepath.Join(env.tmpDir, "workspace")
		config := cmd.Config{
			Repos: cmd.ReposConfig{
				ProjectsDir: absPath,
				PerUserDir:  false,
			},
		}
		cmd.SetConfig(config)

		projectsDir, err := cmd.GetProjectsDirForUser("testuser")
		if err != nil {
			t.Fatalf("GetProjectsDirForUser() returned error: %v", err)
		}

		if projectsDir != absPath {
			t.Errorf("GetProjectsDirForUser() = %v, want %v", projectsDir, absPath)
		}
	})

	t.Run("per-user directory enabled", func(t *testing.T) {
		config := cmd.Config{
			Repos: cmd.ReposConfig{
				ProjectsDir: "~/Projects",
				PerUserDir:  true,
			},
		}
		cmd.SetConfig(config)

		projectsDir, err := cmd.GetProjectsDirForUser("testuser")
		if err != nil {
			t.Fatalf("GetProjectsDirForUser() returned error: %v", err)
		}

		expectedDir := filepath.Join(env.tmpDir, "Projects", "testuser")
		if projectsDir != expectedDir {
			t.Errorf("GetProjectsDirForUser() = %v, want %v", projectsDir, expectedDir)
		}
	})
}

func TestConfigValidation(t *testing.T) {
	env := setupTempHome(t)
	defer env.cleanup()

	t.Run("valid config with projects directory", func(t *testing.T) {
		configPath := filepath.Join(env.tmpDir, "valid-projects-config.yml")
		configContent := `repos:
  projects_dir: ~/Projects`
		if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
			t.Fatalf("Failed to write config file: %v", err)
		}

		config := cmd.LoadConfig(configPath)
		if config.Repos.ProjectsDir != "~/Projects" {
			t.Errorf("Expected ProjectsDir to be ~/Projects, got %s", config.Repos.ProjectsDir)
		}
	})

	t.Run("config with invalid projects directory", func(t *testing.T) {
		configPath := filepath.Join(env.tmpDir, "invalid-projects-config.yml")
		configContent := `repos:
  projects_dir: ""`
		if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
			t.Fatalf("Failed to write config file: %v", err)
		}

		config := cmd.LoadConfig(configPath)
		if config.Repos.ProjectsDir != "~/Projects" {
			t.Errorf("Expected fallback ProjectsDir to be ~/Projects, got %s", config.Repos.ProjectsDir)
		}
	})

	t.Run("config with invalid cache TTL repos", func(t *testing.T) {
		configPath := filepath.Join(env.tmpDir, "invalid-ttl-repos-config.yml")
		configContent := `performance:
  cache:
    repos: "invalid"`
		if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
			t.Fatalf("Failed to write config file: %v", err)
		}

		config := cmd.LoadConfig(configPath)
		if config.Performance.Cache.Repos != "24h" {
			t.Errorf("Expected fallback Repos cache TTL to be 24h, got %s", config.Performance.Cache.Repos)
		}
	})

	t.Run("config with invalid cache TTL readme", func(t *testing.T) {
		configPath := filepath.Join(env.tmpDir, "invalid-ttl-readme-config.yml")
		configContent := `performance:
  cache:
    readme: "invalid"`
		if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
			t.Fatalf("Failed to write config file: %v", err)
		}

		config := cmd.LoadConfig(configPath)
		if config.Performance.Cache.Readme != "24h" {
			t.Errorf("Expected fallback Readme cache TTL to be 24h, got %s", config.Performance.Cache.Readme)
		}
	})

	t.Run("config with invalid cache TTL username", func(t *testing.T) {
		configPath := filepath.Join(env.tmpDir, "invalid-ttl-username-config.yml")
		configContent := `performance:
  cache:
    username: "invalid"`
		if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
			t.Fatalf("Failed to write config file: %v", err)
		}

		config := cmd.LoadConfig(configPath)
		if config.Performance.Cache.Username != "90d" {
			t.Errorf("Expected fallback Username cache TTL to be 90d, got %s", config.Performance.Cache.Username)
		}
	})

	t.Run("config with invalid affiliations falls back to default", func(t *testing.T) {
		configPath := filepath.Join(env.tmpDir, "invalid-affiliations-config.yml")
		configContent := `repos:
  affiliations: "invalid"`
		if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
			t.Fatalf("Failed to write config file: %v", err)
		}

		config := cmd.LoadConfig(configPath)
		if config.Repos.Affiliations != cmd.DefaultAffiliations {
			t.Errorf("Expected fallback Affiliations to be %q, got %q", cmd.DefaultAffiliations, config.Repos.Affiliations)
		}
	})
}

func TestParseAffiliations(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantKey string
		wantFlg string
		wantErr bool
	}{
		{"empty defaults to owner", "", "owner", "owner", false},
		{"owner only", "owner", "owner", "owner", false},
		{"all shorthand", "all", "all", "all", false},
		{"collaborator only", "collaborator", "collaborator", "collaborator", false},
		{"dedup and sort", "owner, collaborator, OWNER", "collaborator-owner", "collaborator,owner", false},
		{"all plus owner normalizes to all", "owner,all", "all", "all", false},
		{"unsupported value", "admin", "", "", true},
		{"only commas", " , , ", "", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := cmd.ParseAffiliations(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseAffiliations(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if key := cmd.FormatAffiliationsKey(got); key != tt.wantKey {
				t.Errorf("FormatAffiliationsKey(%v) = %q, want %q", got, key, tt.wantKey)
			}
			if flg := cmd.FormatAffiliationsFlag(got); flg != tt.wantFlg {
				t.Errorf("FormatAffiliationsFlag(%v) = %q, want %q", got, flg, tt.wantFlg)
			}
		})
	}
}

func TestToggleAffiliations(t *testing.T) {
	if got := cmd.ToggleAffiliations("owner"); got != "all" {
		t.Errorf("ToggleAffiliations(owner) = %q, want all", got)
	}
	if got := cmd.ToggleAffiliations("all"); got != "owner" {
		t.Errorf("ToggleAffiliations(all) = %q, want owner", got)
	}
	if got := cmd.ToggleAffiliations("collaborator"); got != "owner" {
		t.Errorf("ToggleAffiliations(collaborator) = %q, want owner", got)
	}
}
