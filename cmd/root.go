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
	previewReadme       bool
	listUser            string
	listAffiliations    string
	listStateFile       string
	listRefresh         bool
	listToggle          bool
	listToggleAction    bool
	listCycle           string
	listCycleAction     string
	listReloadSync      bool
	listSplitFooter     bool
	listClickFooter     bool
	listReadmeHint      bool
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
		state := resolveInteractiveState(previewStateFile, previewAffiliations)

		repos, err := GetReposForAffiliations(targetUser, state.Affiliations)
		if err != nil {
			if previewReadme {
				fmt.Println("README unavailable right now.")
				return
			}
			fmt.Println("Error fetching repos for preview:", err)
			return
		}

		targetRepo := FindRepoByName(repos, repoName)
		if targetRepo == nil {
			if previewReadme {
				fmt.Printf("No README found for %s.\n", repoName)
				return
			}
			fmt.Printf("Repository %s not found.\n", repoName)
			return
		}

		if previewReadme {
			fmt.Print(RenderReadmePreview(targetRepo.FullName()))
			return
		}

		fmt.Print(BuildRepoPreviewWithFullName(*targetRepo, shouldUseFullName(state.Affiliations)))
	},
}

var ListCmd = &cobra.Command{
	Use:    "list",
	Short:  "List repository names (used by fzf reload)",
	Hidden: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		targetUser := resolveFlagValue(listUser, User)
		if listClickFooter {
			action := ResolveClickFooterAction(targetUser, listReadmeHint, os.Getenv("FZF_CLICK_FOOTER_WORD"), os.Getenv("FZF_CLICK_FOOTER_COLUMN"))
			if action != "" {
				fmt.Print(action)
			}
			return nil
		}

		state := resolveInteractiveState(listStateFile, listAffiliations)

		actionField := resolveCycleField(listCycleAction, listToggleAction)
		if actionField != "" {
			nextState, err := cycleInteractiveState(targetUser, actionField, state)
			if err != nil {
				return err
			}
			if listStateFile != "" {
				if err := writeInteractiveState(listStateFile, nextState); err != nil {
					return fmt.Errorf("failed to update interactive state: %w", err)
				}
			}
			reloadCmd := buildReloadCommandWithOptions(reloadOptions{
				user:         targetUser,
				affiliations: nextState.Affiliations,
				stateFile:    listStateFile,
				sortBy:       nextState.SortBy,
				language:     nextState.Language,
				repoType:     nextState.RepoType,
			})
			header := BuildInteractiveHeader(targetUser, nextState)
			if listSplitFooter {
				header = BuildInteractiveStateHeader(targetUser, nextState)
			}
			fmt.Printf("%s(%s)+change-header(%s)", reloadActionName(listReloadSync), reloadCmd, header)
			return nil
		}

		cycleField := resolveCycleField(listCycle, listToggle)
		shouldPersist := false
		if cycleField != "" {
			nextState, err := cycleInteractiveState(targetUser, cycleField, state)
			if err != nil {
				return err
			}
			state = nextState
			shouldPersist = listStateFile != ""
		}

		oldRefresh := RefreshCache
		RefreshCache = listRefresh || (cycleField == "" && listStateFile == "")
		defer func() { RefreshCache = oldRefresh }()

		sortedRepos, err := processRepositoriesWithFilters(targetUser, state.Affiliations, state.RepoType, state.Language, state.SortBy)
		if err != nil {
			return err
		}

		if shouldPersist {
			if err := writeInteractiveState(listStateFile, state); err != nil {
				return fmt.Errorf("failed to update interactive state: %w", err)
			}
		}

		useFullName := shouldUseFullName(state.Affiliations)
		for _, name := range extractRepoNamesForMode(sortedRepos, useFullName) {
			fmt.Println(name)
		}
		return nil
	},
}

func resolveCycleField(explicitField string, legacyToggle bool) string {
	if explicitField != "" {
		return explicitField
	}
	if legacyToggle {
		return CycleFieldScope
	}
	return ""
}

func resolveFlagValue(primary, fallback string) string {
	if primary != "" {
		return primary
	}
	return fallback
}

func resolveInteractiveState(stateFile, flagAffiliations string) InteractiveState {
	aff := resolveFlagValue(flagAffiliations, Affiliations)
	if aff == "" {
		aff = DefaultAffiliations
	}
	fallback := InteractiveState{
		Affiliations: aff,
		SortBy:       SortBy,
		Language:     LanguageFilter,
		RepoType:     RepoType,
	}
	if stateFile != "" {
		return ReadInteractiveState(stateFile, fallback)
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
	PreviewCmd.Flags().BoolVar(&previewReadme, "readme", false, "Render the repository README instead of metadata")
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
	ListCmd.Flags().StringVar(&listCycle, "cycle", "", "Cycle interactive field (scope, sort, language, type) before listing")
	ListCmd.Flags().StringVar(&listCycleAction, "cycle-action", "", "Cycle interactive field and emit fzf actions to reload and update header")
	ListCmd.Flags().BoolVar(&listReloadSync, "reload-sync", false, "Emit reload-sync instead of reload in cycle actions")
	ListCmd.Flags().BoolVar(&listSplitFooter, "split-footer", false, "Emit state-only header in cycle actions (when footer is separate)")
	ListCmd.Flags().BoolVar(&listClickFooter, "click-footer", false, "Resolve an fzf click-footer event into a trigger action")
	ListCmd.Flags().BoolVar(&listReadmeHint, "readme-hint", false, "Include v:readme shortcut when resolving click-footer events")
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

	initialState := InteractiveState{
		Affiliations: initialAffiliations,
		SortBy:       SortBy,
		Language:     LanguageFilter,
		RepoType:     RepoType,
	}

	sortedRepos, err := processRepositoriesWithFilters(User, initialState.Affiliations, initialState.RepoType, initialState.Language, initialState.SortBy)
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
	sf, sfErr := createInteractiveStateFile(initialState)
	if sfErr != nil {
		fmt.Fprintf(os.Stderr, "Warning: Failed to create interactive state file: %v\n", sfErr)
	} else {
		stateFile = sf
		defer func() { _ = os.Remove(stateFile) }()
	}

	repoNames := extractRepoNamesForMode(sortedRepos, IncludesNonOwnerAffiliation(parsedAffiliations))

	selectedNames, err := runFzfSelection(repoNames, User, initialState, stateFile)
	if err != nil {
		if err.Error() == "selection cancelled" {
			fmt.Println("Selection cancelled.")
			return nil
		}
		return err
	}

	finalState := initialState
	if stateFile != "" {
		finalState = ReadInteractiveState(stateFile, initialState)
	}

	oldRefresh := RefreshCache
	RefreshCache = false
	finalRepos, err := processRepositoriesWithFilters(User, finalState.Affiliations, finalState.RepoType, finalState.Language, finalState.SortBy)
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
	return buildPreviewCommandWithOptions(user, affiliations, stateFile, false)
}

func buildPreview2Command(user, affiliations, stateFile string) string {
	return buildPreviewCommandWithOptions(user, affiliations, stateFile, true)
}

func buildPreviewCommandWithOptions(user, affiliations, stateFile string, readme bool) string {
	cmdInvocation := GetCommandInvocation()
	var parts []string
	parts = append(parts, cmdInvocation, "preview", "{}")
	if readme {
		parts = append(parts, "--readme")
	}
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

func buildClickFooterCommand(user string, includeReadme bool) string {
	parts := []string{GetCommandInvocation(), "list", "--click-footer"}
	if user != "" {
		parts = append(parts, "--user", user)
	}
	if includeReadme {
		parts = append(parts, "--readme-hint")
	}
	return strings.Join(parts, " ")
}

type reloadOptions struct {
	user         string
	affiliations string
	stateFile    string
	sortBy       string
	language     string
	repoType     string
	refresh      bool
	cycleField   string
	cycleAction  string
	reloadSync   bool
	splitFooter  bool
}

func reloadActionName(useReloadSync bool) string {
	if useReloadSync {
		return "reload-sync"
	}
	return "reload"
}

func BuildReloadCommand(user string) string {
	return buildReloadCommandWithOptions(reloadOptions{
		user:         user,
		affiliations: Affiliations,
		sortBy:       SortBy,
		language:     LanguageFilter,
		repoType:     RepoType,
	})
}

func buildReloadCommandWithOptions(opts reloadOptions) string {
	cmdInvocation := GetCommandInvocation()
	var parts []string
	parts = append(parts, cmdInvocation, "list")
	if configPath != "" && configPath != DefaultConfigPath {
		parts = append(parts, "--config", quoteArgIfNeeded(configPath))
	}
	if opts.user != "" {
		parts = append(parts, "--user", opts.user)
	}
	if opts.stateFile != "" {
		// State file is the single source of truth for affiliations, sort, language, and type.
		parts = append(parts, "--state-file", quoteArgIfNeeded(opts.stateFile))
	} else {
		appendReloadFilterArgs(&parts, opts)
	}
	if opts.refresh {
		parts = append(parts, "--refresh")
	}
	if opts.cycleField != "" {
		parts = append(parts, "--cycle", opts.cycleField)
	}
	if opts.cycleAction != "" {
		parts = append(parts, "--cycle-action", opts.cycleAction)
		if opts.reloadSync {
			parts = append(parts, "--reload-sync")
		}
		if opts.splitFooter {
			parts = append(parts, "--split-footer")
		}
	}
	return strings.Join(parts, " ")
}

func appendReloadFilterArgs(parts *[]string, opts reloadOptions) {
	if opts.affiliations != "" && opts.affiliations != DefaultAffiliations {
		*parts = append(*parts, "--affiliations", opts.affiliations)
	}
	if opts.repoType != "" {
		*parts = append(*parts, "--type", quoteArgIfNeeded(opts.repoType))
	}
	if opts.language != "" {
		*parts = append(*parts, "--language", quoteArgIfNeeded(opts.language))
	}
	if opts.sortBy != "" {
		*parts = append(*parts, "--sort", quoteArgIfNeeded(opts.sortBy))
	}
}

// BuildFzfHeader returns the fzf header text showing scope toggle shortcut.
func BuildFzfHeader(user, affiliations string) string {
	if user != "" {
		return "Ctrl+r: refresh"
	}
	return fmt.Sprintf("Ctrl+r: refresh | Ctrl+o: toggle scope [%s]", formatScopeLabel(affiliations))
}

const (
	minFzfPreviewLabelMajor       = 0
	minFzfPreviewLabelMinor       = 35
	minFzfReloadSyncMajor         = 0
	minFzfReloadSyncMinor         = 36
	minFzfTransformMajor          = 0
	minFzfTransformMinor          = 45
	minFzfHighlightMajor          = 0
	minFzfHighlightMinor          = 52
	minFzfGhostMajor              = 0
	minFzfGhostMinor              = 61
	minFzfFooterMajor             = 0
	minFzfFooterMinor             = 63
	minFzfClickFooterMajor        = 0
	minFzfClickFooterMinor        = 65
	minFzfIDNthMajor              = 0
	minFzfIDNthMinor              = 71
	minFzfFooterBorderInlineMajor = 0
	minFzfFooterBorderInlineMinor = 72
	minFzfPreview2Major           = 0
	minFzfPreview2Minor           = 77

	fzfPreviewLabelIcon = ""
	fzfReadmeLabelIcon  = "󰈙"
	fzfPreviewLabel     = " " + fzfPreviewLabelIcon + " Metadata "
	fzfPreview2Label    = " " + fzfReadmeLabelIcon + " README "
	fzfPreview2Window   = "35%:wrap:border-top"
	fzfGhostText        = "Filter repositories..."
	fzfDefaultColors    = "hl:reverse,hl+:bold:reverse,selected-hl:reverse"
	fzfLegacyColors     = "hl:reverse,hl+:bold:reverse"
)

// FzfCapabilities captures version-gated fzf features detected from `fzf --version`.
type FzfCapabilities struct {
	PreviewLabel       bool // 0.35+ (--preview-label)
	ReloadSync         bool // 0.36+ (reload-sync)
	Transform          bool // 0.45+ (transform)
	Highlight          bool // 0.52+ (--highlight-line, selected-hl)
	Ghost              bool // 0.61+ (--ghost)
	Footer             bool // 0.63+ (--footer, bg-transform-preview-label)
	ClickFooter        bool // 0.65+ (click-footer)
	IDNth              bool // 0.71+ (--track --id-nth=1)
	FooterBorderInline bool // 0.72+ (--footer-border=inline; line on 0.63-0.71)
	Preview2           bool // 0.77+ (--preview2, hl-bg, restore-excluded)
}

func fzfVersionOutput() string {
	out, err := exec.Command("fzf", "--version").Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// DetectFzfCapabilities evaluates all supported feature gates from `fzf --version` output.
func DetectFzfCapabilities(versionOutput string) FzfCapabilities {
	return FzfCapabilities{
		PreviewLabel:       isFzfVersionAtLeast(versionOutput, minFzfPreviewLabelMajor, minFzfPreviewLabelMinor),
		ReloadSync:         isFzfVersionAtLeast(versionOutput, minFzfReloadSyncMajor, minFzfReloadSyncMinor),
		Transform:          isFzfVersionAtLeast(versionOutput, minFzfTransformMajor, minFzfTransformMinor),
		Highlight:          isFzfVersionAtLeast(versionOutput, minFzfHighlightMajor, minFzfHighlightMinor),
		Ghost:              isFzfVersionAtLeast(versionOutput, minFzfGhostMajor, minFzfGhostMinor),
		Footer:             isFzfVersionAtLeast(versionOutput, minFzfFooterMajor, minFzfFooterMinor),
		ClickFooter:        isFzfVersionAtLeast(versionOutput, minFzfClickFooterMajor, minFzfClickFooterMinor),
		IDNth:              isFzfVersionAtLeast(versionOutput, minFzfIDNthMajor, minFzfIDNthMinor),
		FooterBorderInline: isFzfVersionAtLeast(versionOutput, minFzfFooterBorderInlineMajor, minFzfFooterBorderInlineMinor),
		Preview2:           isFzfVersionAtLeast(versionOutput, minFzfPreview2Major, minFzfPreview2Minor),
	}
}

func SupportsFzfReloadSync() bool {
	return isFzfVersionAtLeast(fzfVersionOutput(), minFzfReloadSyncMajor, minFzfReloadSyncMinor)
}

func SupportsFzfTransform() bool {
	return isFzfVersionAtLeast(fzfVersionOutput(), minFzfTransformMajor, minFzfTransformMinor)
}

func SupportsFzfGhost() bool {
	return isFzfVersionAtLeast(fzfVersionOutput(), minFzfGhostMajor, minFzfGhostMinor)
}

func SupportsFzfFooter() bool {
	return isFzfVersionAtLeast(fzfVersionOutput(), minFzfFooterMajor, minFzfFooterMinor)
}

func SupportsFzfClickFooter() bool {
	return isFzfVersionAtLeast(fzfVersionOutput(), minFzfClickFooterMajor, minFzfClickFooterMinor)
}

func SupportsFzfIDNth() bool {
	return isFzfVersionAtLeast(fzfVersionOutput(), minFzfIDNthMajor, minFzfIDNthMinor)
}

func SupportsFzfPreview2() bool {
	return isFzfVersionAtLeast(fzfVersionOutput(), minFzfPreview2Major, minFzfPreview2Minor)
}

// IsFzfVersionAtLeast reports whether fzf --version output is at least minMajor.minMinor.
func IsFzfVersionAtLeast(versionOutput string, minMajor, minMinor int) bool {
	return isFzfVersionAtLeast(versionOutput, minMajor, minMinor)
}

func isFzfVersionAtLeast(versionOutput string, minMajor, minMinor int) bool {
	fields := strings.Fields(strings.TrimSpace(versionOutput))
	if len(fields) == 0 {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(fields[0], "v"), ".")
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
	if major != minMajor {
		return major > minMajor
	}
	return minor >= minMinor
}

// HasFzfColorConfig reports whether FZF_DEFAULT_OPTS or FZF_DEFAULT_OPTS_FILE configures --color.
func HasFzfColorConfig(defaultOpts, defaultOptsFile string) bool {
	if strings.Contains(defaultOpts, "--color") {
		return true
	}
	if defaultOptsFile == "" {
		return false
	}
	data, err := os.ReadFile(defaultOptsFile)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.Contains(trimmed, "--color") {
			return true
		}
	}
	return false
}

func defaultFzfColorArg(caps FzfCapabilities) string {
	if caps.Highlight {
		return "--color=" + fzfDefaultColors
	}
	return "--color=" + fzfLegacyColors
}

type keyCycleBinding struct {
	key   string
	field string
}

// BuildInteractiveBindings returns fzf --bind arguments for interactive scope, sort, language, and type toggles.
func BuildInteractiveBindings(user, stateFile string, state InteractiveState, useTransform bool) []string {
	return BuildInteractiveBindingsWithCapabilities(user, stateFile, state, FzfCapabilities{
		Transform: useTransform,
	})
}

// BuildInteractiveBindingsWithCapabilities returns interactive toggle bindings respecting fzf feature gates.
func BuildInteractiveBindingsWithCapabilities(user, stateFile string, state InteractiveState, caps FzfCapabilities) []string {
	var bindings []keyCycleBinding
	if user == "" {
		bindings = append(bindings, keyCycleBinding{key: "ctrl-o", field: CycleFieldScope})
	}
	bindings = append(bindings,
		keyCycleBinding{key: "ctrl-s", field: CycleFieldSort},
		keyCycleBinding{key: "ctrl-l", field: CycleFieldLanguage},
		keyCycleBinding{key: "ctrl-x", field: CycleFieldType},
	)

	reloadAction := reloadActionName(caps.ReloadSync)
	args := make([]string, 0, len(bindings)*2)
	for _, b := range bindings {
		opts := reloadOptions{
			user:         user,
			affiliations: state.Affiliations,
			stateFile:    stateFile,
			reloadSync:   caps.ReloadSync,
			splitFooter:  caps.Footer,
		}
		var action string
		if caps.Transform {
			opts.cycleAction = b.field
			action = "transform(" + buildReloadCommandWithOptions(opts) + ")"
		} else {
			opts.cycleField = b.field
			action = reloadAction + "(" + buildReloadCommandWithOptions(opts) + ")"
		}
		args = append(args, "--bind", b.key+":"+action)
	}
	return args
}

// BuildFzfArgs constructs fzf CLI arguments using detected feature capabilities and color configuration.
func BuildFzfArgs(user string, state InteractiveState, stateFile string, caps FzfCapabilities, hasColorConfig bool) []string {
	previewCmd := buildPreviewCommand(user, state.Affiliations, stateFile)
	reloadCmd := buildReloadCommandWithOptions(reloadOptions{
		user:         user,
		affiliations: state.Affiliations,
		stateFile:    stateFile,
		sortBy:       state.SortBy,
		language:     state.Language,
		repoType:     state.RepoType,
		refresh:      stateFile != "",
	})

	args := []string{
		"--multi",
		"--preview", previewCmd,
		"--bind", "ctrl-r:" + reloadActionName(caps.ReloadSync) + "(" + reloadCmd + ")",
	}

	if caps.Highlight {
		args = append(args, "--highlight-line")
	}
	if !hasColorConfig {
		args = append(args, defaultFzfColorArg(caps))
	}
	if caps.Ghost {
		args = append(args, "--ghost="+fzfGhostText)
	}
	if caps.IDNth {
		args = append(args, "--track", "--id-nth=1")
	}

	args = append(args, buildFzfHeaderFooterArgs(user, state, stateFile, caps)...)
	args = append(args, buildFzfPreview2Args(user, state, stateFile, caps)...)

	if stateFile != "" {
		args = append(args, BuildInteractiveBindingsWithCapabilities(user, stateFile, state, caps)...)
	}

	return args
}

func footerBorderArg(caps FzfCapabilities) string {
	if caps.FooterBorderInline {
		return "--footer-border=inline"
	}
	return "--footer-border=line"
}

func buildFzfHeaderFooterArgs(user string, state InteractiveState, stateFile string, caps FzfCapabilities) []string {
	if caps.Footer && stateFile != "" {
		args := []string{
			"--header", BuildInteractiveStateHeader(user, state),
			"--footer", BuildInteractiveFooter(user, caps.Preview2),
			footerBorderArg(caps),
			"--bind", fmt.Sprintf(`focus:bg-transform-preview-label:printf " %s %%s \n" {}`, fzfPreviewLabelIcon),
		}
		if caps.PreviewLabel {
			args = append(args, "--preview-label="+fzfPreviewLabel)
		}
		if caps.ClickFooter {
			args = append(args, "--bind", "click-footer:transform:"+buildClickFooterCommand(user, caps.Preview2))
		}
		return args
	}

	header := BuildFzfHeader(user, state.Affiliations)
	if stateFile != "" {
		header = BuildInteractiveHeader(user, state)
	}
	args := []string{"--header", header}
	if caps.PreviewLabel {
		args = append(args, "--preview-label="+fzfPreviewLabel)
	}
	if caps.Footer {
		args = append(args,
			"--bind", fmt.Sprintf(`focus:bg-transform-preview-label:printf " %s %%s \n" {}`, fzfPreviewLabelIcon),
		)
	}
	return args
}

func buildFzfPreview2Args(user string, state InteractiveState, stateFile string, caps FzfCapabilities) []string {
	if !caps.Preview2 {
		return nil
	}
	return []string{
		"--preview2", buildPreview2Command(user, state.Affiliations, stateFile),
		"--preview2-window=" + fzfPreview2Window,
		"--preview2-label=" + fzfPreview2Label,
		"--bind", "ctrl-v:toggle-preview2",
	}
}

func runFzfSelection(repoNames []string, user string, state InteractiveState, stateFile string) ([]string, error) {
	caps := DetectFzfCapabilities(fzfVersionOutput())
	hasColor := HasFzfColorConfig(os.Getenv("FZF_DEFAULT_OPTS"), os.Getenv("FZF_DEFAULT_OPTS_FILE"))
	fzfArgs := BuildFzfArgs(user, state, stateFile, caps, hasColor)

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

func processRepositoriesWithFilters(user, affiliations, repoType, language, sortBy string) ([]Repo, error) {
	repos, err := GetReposForAffiliations(user, affiliations)
	if err != nil {
		return nil, err
	}

	filteredRepos := FilterRepositories(repos, repoType, language)
	sortedRepos := SortRepositories(filteredRepos, sortBy)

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
