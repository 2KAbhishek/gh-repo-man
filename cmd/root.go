package cmd

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

var (
	config     Config
	configPath string
)

// SetConfig allows tests to override the config
func SetConfig(cfg Config) {
	config = cfg
}

var (
	User           string
	RepoType       string
	LanguageFilter string
	SortBy         string
	ProjectsDir    string
	Affiliations   string
	RefreshCache   bool
)

var (
	previewUser         string
	previewAffiliations string
	previewStateFile    string
	listUser            string
	listAffiliations    string
	listStateFile       string
	listRefresh         bool
	listToggle          bool
	listToggleAction    bool
)

var rootCmd = &cobra.Command{
	Use:   "gh-repo-man",
	Short: "A gh extension to manage your repositories.",
	PreRun: func(cmd *cobra.Command, args []string) {
		if ProjectsDir != "" {
			config.Repos.ProjectsDir = ProjectsDir
		}
	},
	Run: func(cmd *cobra.Command, args []string) {
		err := runMain(cmd)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	},
}

var PreviewCmd = &cobra.Command{
	Use:    "preview [repo-name]",
	Short:  "Show details for a repository (used by fzf preview)",
	Hidden: true,
	Args:   cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		repoName := args[0]

		targetUser := resolveFlagValue(previewUser, User)
		targetAffiliations := resolveEffectiveAffiliations(previewStateFile, previewAffiliations)

		repos, err := GetReposForAffiliations(targetUser, targetAffiliations)
		if err != nil {
			fmt.Println("Error fetching repos for preview:", err)
			return
		}

		targetRepo := FindRepoByName(repos, repoName)
		if targetRepo == nil {
			fmt.Printf("Repository %s not found.\n", repoName)
			return
		}

		fmt.Print(BuildRepoPreviewWithFullName(*targetRepo, shouldUseFullName(targetAffiliations)))
	},
}

var ListCmd = &cobra.Command{
	Use:    "list",
	Short:  "List repository names (used by fzf reload)",
	Hidden: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		targetUser := resolveFlagValue(listUser, User)
		targetAffiliations := resolveEffectiveAffiliations(listStateFile, listAffiliations)

		if listToggleAction {
			nextAffiliations := ToggleAffiliations(targetAffiliations)
			if listStateFile != "" {
				if err := writeStateFile(listStateFile, nextAffiliations); err != nil {
					return fmt.Errorf("failed to update toggle state: %w", err)
				}
			}
			reloadCmd := buildReloadCommandWithOptions(targetUser, nextAffiliations, listStateFile, false, false, false)
			header := BuildFzfHeader(targetUser, nextAffiliations)
			fmt.Printf("reload(%s)+change-header(%s)", reloadCmd, header)
			return nil
		}

		shouldPersistToggle := false
		if listToggle {
			targetAffiliations = ToggleAffiliations(targetAffiliations)
			shouldPersistToggle = listStateFile != ""
		}

		oldRefresh := RefreshCache
		RefreshCache = listRefresh || (!listToggle && listStateFile == "")
		defer func() { RefreshCache = oldRefresh }()

		sortedRepos, err := processRepositoriesForAffiliations(targetUser, targetAffiliations)
		if err != nil {
			return err
		}

		if shouldPersistToggle {
			if err := writeStateFile(listStateFile, targetAffiliations); err != nil {
				return fmt.Errorf("failed to update toggle state: %w", err)
			}
		}

		useFullName := shouldUseFullName(targetAffiliations)
		for _, name := range extractRepoNamesForMode(sortedRepos, useFullName) {
			fmt.Println(name)
		}
		return nil
	},
}

func resolveFlagValue(primary, fallback string) string {
	if primary != "" {
		return primary
	}
	return fallback
}

func resolveEffectiveAffiliations(stateFile, flagAffiliations string) string {
	fallback := resolveFlagValue(flagAffiliations, Affiliations)
	if fallback == "" {
		fallback = DefaultAffiliations
	}
	if stateFile != "" {
		return readStateFile(stateFile, fallback)
	}
	return fallback
}

func shouldUseFullName(affiliations string) bool {
	parsed, err := ParseAffiliations(affiliations)
	return err == nil && IncludesNonOwnerAffiliation(parsed)
}

func formatScopeLabel(affiliations string) string {
	parsed, err := ParseAffiliations(affiliations)
	if err != nil {
		return AffiliationOwner
	}
	return FormatAffiliationsKey(parsed)
}

func createStateFile(affiliations string) (string, error) {
	tmpFile, err := os.CreateTemp("", "gh-repo-man-state-*")
	if err != nil {
		return "", err
	}
	name := tmpFile.Name()
	if err := tmpFile.Chmod(0o600); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(name)
		return "", err
	}
	if _, err := tmpFile.WriteString(affiliations); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(name)
		return "", err
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

func readStateFile(path, fallback string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return fallback
	}
	raw := strings.TrimSpace(string(data))
	parsed, err := ParseAffiliations(raw)
	if err != nil {
		return fallback
	}
	return FormatAffiliationsFlag(parsed)
}

func writeStateFile(path, affiliations string) error {
	return atomicWriteFile(path, []byte(affiliations))
}

func GetCommandInvocation() string {
	if exe, err := os.Executable(); err == nil && exe != "" {
		base := filepath.Base(exe)
		if !strings.HasSuffix(base, ".test") && !strings.HasPrefix(base, "___") {
			if strings.Contains(exe, " ") {
				return `"` + exe + `"`
			}
			return exe
		}
	}
	if _, err := exec.LookPath("gh-repo-man"); err == nil {
		return "gh-repo-man"
	}
	return "gh repo-man"
}

func Execute() {
	SetConfigAndUpdateIcons(LoadConfig(configPath))

	if SortBy == "" {
		SortBy = config.Repos.SortBy
	}
	if RepoType == "" {
		RepoType = config.Repos.RepoType
	}
	if LanguageFilter == "" {
		LanguageFilter = config.Repos.Language
	}
	if Affiliations == "" {
		Affiliations = config.Repos.Affiliations
	}
	if Affiliations == "" {
		Affiliations = DefaultAffiliations
	}

	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

const (
	flagConfig       = "config"
	flagAffiliations = "affiliations"
)

func init() {
	rootCmd.Flags().StringVarP(&User, "user", "u", "", "The user to fetch repositories for.")
	rootCmd.Flags().StringVarP(&configPath, flagConfig, "c", DefaultConfigPath, "Path to configuration file.")
	rootCmd.Flags().StringVarP(&RepoType, "type", "t", "", "Filter by repository type (archived, forked, private, template)")
	rootCmd.Flags().StringVarP(&LanguageFilter, "language", "l", "", "Filter by primary language")
	rootCmd.Flags().StringVarP(&SortBy, "sort", "s", "", "Sort repositories by (created, forks, issues, language, name, pushed, size, stars, updated)")
	rootCmd.Flags().StringVarP(&ProjectsDir, "dir", "d", "", "Directory where repositories will be cloned (overrides config)")
	rootCmd.Flags().StringVarP(&Affiliations, flagAffiliations, "a", "", "Filter by repository affiliations (owner, collaborator, organization_member, or all)")
	rootCmd.Flags().BoolVarP(&RefreshCache, "refresh", "r", false, "Force refresh repositories from GitHub, bypassing cache")

	PreviewCmd.Flags().StringVar(&previewUser, "user", "", "The user whose repositories to search for preview")
	PreviewCmd.Flags().StringVarP(&configPath, flagConfig, "c", DefaultConfigPath, "Path to configuration file.")
	PreviewCmd.Flags().StringVar(&previewAffiliations, flagAffiliations, "", "Repository affiliations to search for preview")
	PreviewCmd.Flags().StringVar(&previewStateFile, "state-file", "", "Internal path to active affiliation state file")
	rootCmd.AddCommand(PreviewCmd)

	ListCmd.Flags().StringVar(&listUser, "user", "", "The user whose repositories to list")
	ListCmd.Flags().StringVarP(&configPath, flagConfig, "c", DefaultConfigPath, "Path to configuration file.")
	ListCmd.Flags().StringVarP(&RepoType, "type", "t", "", "Filter by repository type")
	ListCmd.Flags().StringVarP(&LanguageFilter, "language", "l", "", "Filter by primary language")
	ListCmd.Flags().StringVarP(&SortBy, "sort", "s", "", "Sort repositories by")
	ListCmd.Flags().StringVar(&listAffiliations, flagAffiliations, "", "Repository affiliations to list")
	ListCmd.Flags().StringVar(&listStateFile, "state-file", "", "Internal path to active affiliation state file")
	ListCmd.Flags().BoolVar(&listRefresh, "refresh", false, "Force refresh repositories from GitHub")
	ListCmd.Flags().BoolVar(&listToggle, "toggle", false, "Toggle between owner and all affiliations before listing")
	ListCmd.Flags().BoolVar(&listToggleAction, "toggle-action", false, "Toggle state and emit fzf actions to reload and update header")
	rootCmd.AddCommand(ListCmd)
}

func resolveRunAffiliations(user, affiliations string, explicit bool) (string, []string, error) {
	if user != "" && !explicit {
		return AffiliationOwner, []string{AffiliationOwner}, nil
	}
	parsed, err := ValidateAffiliationsForUser(user, affiliations)
	if err != nil {
		return "", nil, err
	}
	return FormatAffiliationsFlag(parsed), parsed, nil
}

func runMain(command *cobra.Command) error {
	initialAffiliations, parsedAffiliations, err := resolveRunAffiliations(
		User, Affiliations, command.Flags().Changed(flagAffiliations),
	)
	if err != nil {
		return err
	}

	sortedRepos, err := processRepositoriesForAffiliations(User, initialAffiliations)
	if err != nil {
		return err
	}

	if len(sortedRepos) == 0 {
		fmt.Println("No repositories found matching the criteria.")
		if User == "" && !IncludesNonOwnerAffiliation(parsedAffiliations) {
			fmt.Println("Try --affiliations all to include collaborator and organization repositories.")
		}
		return nil
	}

	stateFile := ""
	if User == "" {
		sf, sfErr := createStateFile(initialAffiliations)
		if sfErr != nil {
			fmt.Fprintf(os.Stderr, "Warning: Failed to create toggle state file: %v\n", sfErr)
		} else {
			stateFile = sf
			defer func() { _ = os.Remove(stateFile) }()
		}
	}

	repoNames := extractRepoNamesForMode(sortedRepos, IncludesNonOwnerAffiliation(parsedAffiliations))

	selectedNames, err := runFzfSelection(repoNames, User, initialAffiliations, stateFile)
	if err != nil {
		if err.Error() == "selection cancelled" {
			fmt.Println("Selection cancelled.")
			return nil
		}
		return err
	}

	finalAffiliations := initialAffiliations
	if stateFile != "" {
		finalAffiliations = readStateFile(stateFile, initialAffiliations)
	}

	oldRefresh := RefreshCache
	RefreshCache = false
	finalRepos, err := processRepositoriesForAffiliations(User, finalAffiliations)
	RefreshCache = oldRefresh
	if err != nil {
		finalRepos = sortedRepos
	}

	return handleRepoSelection(selectedNames, finalRepos)
}

func handleRepoSelection(selectedNames []string, sortedRepos []Repo) error {
	if len(selectedNames) == 0 {
		fmt.Println("No repositories selected.")
		return nil
	}

	repoMap := BuildRepoMap(sortedRepos)
	selectedRepos := SelectReposByNames(repoMap, selectedNames)

	if len(selectedRepos) > 0 {
		err := CloneRepos(selectedRepos)
		if err != nil {
			return fmt.Errorf("error during cloning: %w", err)
		}
		err = HandlePostClone(selectedRepos)
		if err != nil {
			return fmt.Errorf("error during post-clone handling: %w", err)
		}
	} else {
		fmt.Println("No repositories selected.")
	}

	return nil
}

func quoteArgIfNeeded(arg string) string {
	if strings.ContainsAny(arg, " \t") && !(strings.HasPrefix(arg, `"`) && strings.HasSuffix(arg, `"`)) {
		return `"` + arg + `"`
	}
	return arg
}

func buildPreviewCommand(user, affiliations, stateFile string) string {
	cmdInvocation := GetCommandInvocation()
	var parts []string
	parts = append(parts, cmdInvocation, "preview", "{}")
	if configPath != "" && configPath != DefaultConfigPath {
		parts = append(parts, "--config", quoteArgIfNeeded(configPath))
	}
	if user != "" {
		parts = append(parts, "--user", user)
	}
	if stateFile != "" {
		parts = append(parts, "--state-file", quoteArgIfNeeded(stateFile))
	} else if affiliations != "" && affiliations != DefaultAffiliations {
		parts = append(parts, "--affiliations", affiliations)
	}
	return strings.Join(parts, " ")
}

func BuildReloadCommand(user string) string {
	return buildReloadCommandWithOptions(user, Affiliations, "", false, false, false)
}

func buildReloadCommandWithOptions(user, affiliations, stateFile string, refresh, toggle, toggleAction bool) string {
	cmdInvocation := GetCommandInvocation()
	var parts []string
	parts = append(parts, cmdInvocation, "list")
	if configPath != "" && configPath != DefaultConfigPath {
		parts = append(parts, "--config", quoteArgIfNeeded(configPath))
	}
	if user != "" {
		parts = append(parts, "--user", user)
	}
	if stateFile != "" {
		parts = append(parts, "--state-file", quoteArgIfNeeded(stateFile))
	} else if affiliations != "" && affiliations != DefaultAffiliations {
		parts = append(parts, "--affiliations", affiliations)
	}
	if RepoType != "" {
		parts = append(parts, "--type", quoteArgIfNeeded(RepoType))
	}
	if LanguageFilter != "" {
		parts = append(parts, "--language", quoteArgIfNeeded(LanguageFilter))
	}
	if SortBy != "" {
		parts = append(parts, "--sort", quoteArgIfNeeded(SortBy))
	}
	if refresh {
		parts = append(parts, "--refresh")
	}
	if toggle {
		parts = append(parts, "--toggle")
	}
	if toggleAction {
		parts = append(parts, "--toggle-action")
	}
	return strings.Join(parts, " ")
}

// BuildFzfHeader returns the fzf header text showing available shortcuts and active scope.
func BuildFzfHeader(user, affiliations string) string {
	if user != "" {
		return "Ctrl+r: refresh"
	}
	return fmt.Sprintf("Ctrl+r: refresh | Ctrl+o: toggle scope [%s]", formatScopeLabel(affiliations))
}

const (
	minFzfTransformMajor = 0
	minFzfTransformMinor = 45
)

func supportsFzfTransform() bool {
	out, err := exec.Command("fzf", "--version").Output()
	if err != nil {
		return false
	}
	return isFzfVersionAtLeast(string(out))
}

func isFzfVersionAtLeast(versionOutput string) bool {
	fields := strings.Fields(strings.TrimSpace(versionOutput))
	if len(fields) == 0 {
		return false
	}
	parts := strings.Split(fields[0], ".")
	if len(parts) < 2 {
		return false
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return false
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	if major != minFzfTransformMajor {
		return major > minFzfTransformMajor
	}
	return minor >= minFzfTransformMinor
}

func runFzfSelection(repoNames []string, user, affiliations, stateFile string) ([]string, error) {
	previewCmd := buildPreviewCommand(user, affiliations, stateFile)
	reloadCmd := buildReloadCommandWithOptions(user, affiliations, stateFile, stateFile != "", false, false)
	fzfArgs := []string{
		"--multi",
		"--preview", previewCmd,
		"--bind", "ctrl-r:reload(" + reloadCmd + ")",
		"--header", BuildFzfHeader(user, affiliations),
	}

	if user == "" && stateFile != "" {
		var toggleBinding string
		if supportsFzfTransform() {
			toggleActionCmd := buildReloadCommandWithOptions(user, affiliations, stateFile, false, false, true)
			toggleBinding = "ctrl-o:transform(" + toggleActionCmd + ")"
		} else {
			toggleReloadCmd := buildReloadCommandWithOptions(user, affiliations, stateFile, false, true, false)
			toggleBinding = "ctrl-o:reload(" + toggleReloadCmd + ")"
		}
		fzfArgs = append(fzfArgs, "--bind", toggleBinding)
	}

	fzfCmd := exec.Command("fzf", fzfArgs...)
	fzfCmd.Stdin = strings.NewReader(strings.Join(repoNames, "\n"))
	var out bytes.Buffer
	fzfCmd.Stdout = &out
	fzfCmd.Stderr = os.Stderr

	err := fzfCmd.Run()
	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			exitCode := exitError.ExitCode()
			if exitCode == 130 || exitCode == 1 {
				return nil, fmt.Errorf("selection cancelled")
			}
		}
		return nil, fmt.Errorf("error running fzf: %w", err)
	}

	selectedNames := strings.Split(strings.TrimSpace(out.String()), "\n")
	return selectedNames, nil
}

func processRepositoriesForAffiliations(user, affiliations string) ([]Repo, error) {
	repos, err := GetReposForAffiliations(user, affiliations)
	if err != nil {
		return nil, err
	}

	filteredRepos := FilterRepositories(repos, RepoType, LanguageFilter)
	sortedRepos := SortRepositories(filteredRepos, SortBy)

	return sortedRepos, nil
}

func extractRepoNamesForMode(repos []Repo, useFullName bool) []string {
	repoNames := make([]string, 0, len(repos))
	for _, repo := range repos {
		if useFullName {
			repoNames = append(repoNames, repo.FullName())
		} else {
			repoNames = append(repoNames, repo.Name)
		}
	}
	return repoNames
}

func FindRepoByName(repos []Repo, name string) *Repo {
	for i := range repos {
		if repos[i].FullName() == name {
			return &repos[i]
		}
	}
	for i := range repos {
		if repos[i].Name == name {
			return &repos[i]
		}
	}
	return nil
}
