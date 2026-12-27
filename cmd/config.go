package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type IconConfig struct {
	General   map[string]string `yaml:"general"`
	Languages map[string]string `yaml:"languages"`
}

type ReposConfig struct {
	ProjectsDir  string `yaml:"projects_dir"`
	PerUserDir   bool   `yaml:"per_user_dir"`
	SortBy       string `yaml:"sort_by"`
	RepoType     string `yaml:"repo_type"`
	Language     string `yaml:"language"`
	Affiliations string `yaml:"affiliations"`
}

type UIConfig struct {
	ShowReadmeInPreview bool       `yaml:"show_readme_in_preview"`
	Icons               IconConfig `yaml:"icons"`
}

type CacheConfig struct {
	Repos    string `yaml:"repos"`
	Readme   string `yaml:"readme"`
	Username string `yaml:"username"`
}

type PerformanceConfig struct {
	RepoLimit           string      `yaml:"repo_limit"`
	MaxConcurrentClones int         `yaml:"max_concurrent_clones"`
	Cache               CacheConfig `yaml:"cache"`
}

type CommandConfig struct {
	Enabled bool     `yaml:"enabled"`
	Command string   `yaml:"command"`
	Args    []string `yaml:"args"`
}

type GitConfig struct {
	CloneDepth int      `yaml:"clone_depth"`
	CloneArgs  []string `yaml:"clone_args"`
}

type IntegrationsConfig struct {
	Git       GitConfig     `yaml:"git"`
	PostClone CommandConfig `yaml:"post_clone"`
}

type Config struct {
	Repos        ReposConfig        `yaml:"repos"`
	UI           UIConfig           `yaml:"ui"`
	Performance  PerformanceConfig  `yaml:"performance"`
	Integrations IntegrationsConfig `yaml:"integrations"`
}

const DefaultConfigPath = "~/.config/gh-repo-man/config.yml"

// LoadConfig loads configuration from the specified path with proper error handling
func LoadConfig(path string) Config {
	cfg := getDefaultConfig()

	expandedPath, err := expandPath(path)
	if err != nil {
		return cfg
	}

	f, err := os.Open(expandedPath)
	if err != nil {
		return cfg
	}
	defer f.Close()

	if err := yaml.NewDecoder(f).Decode(&cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: Failed to parse config file %s: %v\n", expandedPath, err)
		return getDefaultConfig()
	}

	cfg = applyDefaults(cfg)

	if err := validateConfig(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: Invalid config in %s: %v\n", expandedPath, err)
		return getDefaultConfig()
	}

	return cfg
}

func SetConfigAndUpdateIcons(cfg Config) {
	config = cfg
}

// GetProjectsDirForUser returns the target directory for a specific user's repositories
func GetProjectsDirForUser(username string) (string, error) {
	projectsDir, err := expandPath(config.Repos.ProjectsDir)
	if err != nil {
		return "", fmt.Errorf("failed to expand projects directory: %w", err)
	}

	if config.Repos.PerUserDir {
		return filepath.Join(projectsDir, username), nil
	}

	return projectsDir, nil
}

// getDefaultConfig returns the default configuration
func getDefaultConfig() Config {
	return Config{
		Repos: ReposConfig{
			ProjectsDir:  "~/Projects",
			PerUserDir:   true,
			SortBy:       "updated",
			RepoType:     "",
			Language:     "",
			Affiliations: DefaultAffiliations,
		},
		UI: UIConfig{
			ShowReadmeInPreview: false,
			Icons: IconConfig{
				General:   GeneralIcons,
				Languages: LanguageIcons,
			},
		},
		Performance: PerformanceConfig{
			RepoLimit:           "1000",
			MaxConcurrentClones: 8,
			Cache: CacheConfig{
				Repos:    "24h",
				Readme:   "24h",
				Username: "90d",
			},
		},
		Integrations: IntegrationsConfig{
			PostClone: CommandConfig{
				Enabled: true,
				Command: "tea",
				Args:    []string{},
			},
			Git: GitConfig{
				CloneDepth: 0,
				CloneArgs:  []string{},
			},
		},
	}
}

func normalizeIconMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	normalized := make(map[string]string, len(m))
	for k, v := range m {
		normalized[strings.ToLower(k)] = v
	}
	return normalized
}

// applyDefaults fills in empty fields with default values
func applyDefaults(cfg Config) Config {
	defaults := getDefaultConfig()

	if cfg.Repos.ProjectsDir == "" {
		cfg.Repos.ProjectsDir = defaults.Repos.ProjectsDir
	}
	if cfg.Repos.Affiliations == "" {
		cfg.Repos.Affiliations = defaults.Repos.Affiliations
	}
	if cfg.Performance.RepoLimit == "" {
		cfg.Performance.RepoLimit = defaults.Performance.RepoLimit
	}
	if cfg.Performance.MaxConcurrentClones == 0 {
		cfg.Performance.MaxConcurrentClones = defaults.Performance.MaxConcurrentClones
	}
	if cfg.Performance.Cache.Repos == "" {
		cfg.Performance.Cache.Repos = defaults.Performance.Cache.Repos
	}
	if cfg.Performance.Cache.Readme == "" {
		cfg.Performance.Cache.Readme = defaults.Performance.Cache.Readme
	}
	if cfg.Performance.Cache.Username == "" {
		cfg.Performance.Cache.Username = defaults.Performance.Cache.Username
	}

	if cfg.UI.Icons.General == nil {
		cfg.UI.Icons = defaults.UI.Icons
	} else {
		cfg.UI.Icons.General = normalizeIconMap(cfg.UI.Icons.General)
	}
	if cfg.UI.Icons.Languages != nil {
		cfg.UI.Icons.Languages = normalizeIconMap(cfg.UI.Icons.Languages)
	}

	return cfg
}

// expandPath expands ~ to the user's home directory
func expandPath(path string) (string, error) {
	if path == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to get user home directory: %w", err)
		}
		return home, nil
	}
	if len(path) > 1 && path[:2] == "~/" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to get user home directory: %w", err)
		}
		return filepath.Join(home, path[2:]), nil
	}
	return path, nil
}

// validateConfig validates the configuration values
func validateConfig(cfg Config) error {
	if _, err := ParseTTL(cfg.Performance.Cache.Repos); err != nil {
		return fmt.Errorf("invalid performance.cache.repos: %w", err)
	}
	if _, err := ParseTTL(cfg.Performance.Cache.Readme); err != nil {
		return fmt.Errorf("invalid performance.cache.readme: %w", err)
	}
	if _, err := ParseTTL(cfg.Performance.Cache.Username); err != nil {
		return fmt.Errorf("invalid performance.cache.username: %w", err)
	}
	if _, err := expandPath(cfg.Repos.ProjectsDir); err != nil {
		return fmt.Errorf("invalid repos.projects_dir: %w", err)
	}
	if _, err := ParseAffiliations(cfg.Repos.Affiliations); err != nil {
		return fmt.Errorf("invalid repos.affiliations: %w", err)
	}

	return nil
}

// ParseAffiliations parses, validates, deduplicates, and sorts affiliation values.
// Supports "owner", "collaborator", "organization_member", and shorthand "all".
func ParseAffiliations(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []string{AffiliationOwner}, nil
	}

	seen := make(map[string]struct{}, 3)
	for _, part := range strings.Split(trimmed, ",") {
		token := strings.ToLower(strings.TrimSpace(part))
		if token == "" {
			continue
		}
		switch token {
		case AffiliationAll:
			seen[AffiliationOwner] = struct{}{}
			seen[AffiliationCollaborator] = struct{}{}
			seen[AffiliationOrganizationMember] = struct{}{}
		case AffiliationOwner, AffiliationCollaborator, AffiliationOrganizationMember:
			seen[token] = struct{}{}
		default:
			return nil, fmt.Errorf("unsupported affiliation %q (supported: %s, %s, %s, %s)",
				token, AffiliationOwner, AffiliationCollaborator, AffiliationOrganizationMember, AffiliationAll)
		}
	}

	if len(seen) == 0 {
		return nil, fmt.Errorf("affiliations cannot be empty")
	}

	result := make([]string, 0, len(seen))
	for k := range seen {
		result = append(result, k)
	}
	sort.Strings(result)
	return result, nil
}

// IncludesNonOwnerAffiliation reports whether parsed affiliations include collaborator or organization_member.
func IncludesNonOwnerAffiliation(affiliations []string) bool {
	for _, aff := range affiliations {
		if aff != AffiliationOwner {
			return true
		}
	}
	return false
}

func formatAffiliations(affiliations []string, sep string) string {
	if len(affiliations) == 0 || (len(affiliations) == 1 && affiliations[0] == AffiliationOwner) {
		return AffiliationOwner
	}
	if len(affiliations) == 3 {
		return AffiliationAll
	}
	return strings.Join(affiliations, sep)
}

// FormatAffiliationsKey returns a stable key suitable for cache filenames and headers.
func FormatAffiliationsKey(affiliations []string) string {
	return formatAffiliations(affiliations, "-")
}

// FormatAffiliationsFlag returns a stable CLI/state-file value for affiliations.
func FormatAffiliationsFlag(affiliations []string) string {
	return formatAffiliations(affiliations, ",")
}

// ToggleAffiliations implements the 2-state interactive toggle between owner and all.
func ToggleAffiliations(current string) string {
	parsed, err := ParseAffiliations(current)
	if err != nil {
		return AffiliationOwner
	}
	if !IncludesNonOwnerAffiliation(parsed) {
		return AffiliationAll
	}
	return AffiliationOwner
}
