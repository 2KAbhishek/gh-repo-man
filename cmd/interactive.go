package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

const (
	CycleFieldScope    = "scope"
	CycleFieldSort     = "sort"
	CycleFieldLanguage = "language"
	CycleFieldType     = "type"

	labelAll     = "all"
	labelUpdated = "updated"
)

// InteractiveState tracks the active filter and sort state for an fzf session.
type InteractiveState struct {
	Affiliations string `json:"affiliations"`
	SortBy       string `json:"sort_by"`
	Language     string `json:"language"`
	RepoType     string `json:"repo_type"`
}

var (
	// SortCycleOrder defines the Ctrl+s sort cycle order.
	SortCycleOrder = []string{"updated", "stars", "name", "created", "forks", "issues", "size", "language"}
	// TypeCycleOrder defines the Ctrl+x type cycle order ("" represents all types).
	TypeCycleOrder = []string{"", "private", "forked", "archived", "template"}
)

func createInteractiveStateFile(state InteractiveState) (string, error) {
	data, err := json.Marshal(state)
	if err != nil {
		return "", err
	}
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
	if _, err := tmpFile.Write(data); err != nil {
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

// ReadInteractiveState loads session state from JSON, falling back to legacy plain-text affiliations.
func ReadInteractiveState(path string, fallback InteractiveState) InteractiveState {
	data, err := os.ReadFile(path)
	if err != nil {
		return fallback
	}
	raw := strings.TrimSpace(string(data))
	if raw == "" {
		return fallback
	}

	var state InteractiveState
	if err := json.Unmarshal([]byte(raw), &state); err == nil {
		if state.Affiliations == "" {
			state.Affiliations = fallback.Affiliations
		} else if parsed, parseErr := ParseAffiliations(state.Affiliations); parseErr == nil {
			state.Affiliations = FormatAffiliationsFlag(parsed)
		} else {
			state.Affiliations = fallback.Affiliations
		}
		return state
	}

	// Backwards compatibility for plain-text affiliation state files.
	parsed, err := ParseAffiliations(raw)
	if err != nil {
		return fallback
	}
	fallback.Affiliations = FormatAffiliationsFlag(parsed)
	return fallback
}

func writeInteractiveState(path string, state InteractiveState) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return atomicWriteFile(path, data)
}

func nextInCycle(order []string, current string) string {
	normalized := strings.ToLower(strings.TrimSpace(current))
	for i, val := range order {
		if strings.ToLower(val) == normalized {
			return order[(i+1)%len(order)]
		}
	}
	return order[0]
}

// NextSort returns the next sort criterion in SortCycleOrder.
func NextSort(current string) string {
	normalized := strings.ToLower(strings.TrimSpace(current))
	if normalized == "" || normalized == "pushed" {
		normalized = labelUpdated
	}
	return nextInCycle(SortCycleOrder, normalized)
}

// NextRepoType returns the next repository type filter in TypeCycleOrder.
func NextRepoType(current string) string {
	return nextInCycle(TypeCycleOrder, current)
}

// ExtractLanguages returns sorted unique non-empty primary languages from repos.
func ExtractLanguages(repos []Repo) []string {
	seen := make(map[string]string)
	for _, repo := range repos {
		name := strings.TrimSpace(repo.PrimaryLanguage.Name)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, exists := seen[key]; !exists {
			seen[key] = name
		}
	}

	languages := make([]string, 0, len(seen))
	for _, lang := range seen {
		languages = append(languages, lang)
	}
	sort.Slice(languages, func(i, j int) bool {
		return strings.ToLower(languages[i]) < strings.ToLower(languages[j])
	})
	return languages
}

// NextLanguage returns the next language filter ("" for all) based on available repo languages.
func NextLanguage(repos []Repo, current string) string {
	languages := ExtractLanguages(repos)
	if len(languages) == 0 {
		return ""
	}
	order := make([]string, 0, len(languages)+1)
	order = append(order, "")
	order = append(order, languages...)
	return nextInCycle(order, current)
}

func formatFilterLabel(value, emptyLabel string) string {
	if strings.TrimSpace(value) == "" {
		return emptyLabel
	}
	return value
}

// BuildInteractiveStateHeader returns only the active filter and sort state for use with a separate footer.
func BuildInteractiveStateHeader(user string, state InteractiveState) string {
	var stateParts []string
	if user == "" {
		stateParts = append(stateParts, "󰉋 "+formatScopeLabel(state.Affiliations))
	}
	stateParts = append(stateParts,
		"󰒺 "+formatFilterLabel(state.SortBy, labelUpdated),
		"󰅩 "+formatFilterLabel(state.Language, labelAll),
		"󰈙 "+formatFilterLabel(state.RepoType, labelAll),
	)
	return strings.Join(stateParts, " · ")
}

func interactiveKeyHints(user string, includeReadme bool) []string {
	keys := []string{"s:sort", "l:lang", "x:type", "r:reload"}
	if user == "" {
		keys = append([]string{"o:scope"}, keys...)
	}
	if includeReadme {
		keys = append(keys, "v:readme")
	}
	return keys
}

// BuildInteractiveFooter returns the 2-line Nerd Font keybind hint block for fzf --footer (0.77+).
func BuildInteractiveFooter(user string, includeReadme bool) string {
	var line1, line2 []string
	if user == "" {
		line1 = []string{"^o 󰉋 scope ", "^s 󰒺 sort  ", "^l 󰅩 lang", "^x 󰈙 type"}
	} else {
		line1 = []string{"^s 󰒺 sort  ", "^l 󰅩 lang  ", "^x 󰈙 type"}
	}
	line2 = []string{"^r 󰑓 reload"}
	if includeReadme {
		line2 = append(line2, "^v  readme")
	}
	line2 = append(line2, "󰌒  multi", "󰌑  open")
	return strings.Join(line1, " · ") + "\n" + strings.Join(line2, " · ")
}

// BuildInteractiveHeader returns a compact fzf header with active state first and Ctrl shown once.
func BuildInteractiveHeader(user string, state InteractiveState) string {
	keys := interactiveKeyHints(user, false)
	var stateParts []string
	if user == "" {
		stateParts = append(stateParts, formatScopeLabel(state.Affiliations))
	}
	stateParts = append(stateParts,
		formatFilterLabel(state.SortBy, labelUpdated),
		"l:"+formatFilterLabel(state.Language, labelAll),
		"t:"+formatFilterLabel(state.RepoType, labelAll),
	)
	return strings.Join(stateParts, " · ") + " | Ctrl: " + strings.Join(keys, " ")
}

func footerHintKey(hint string) string {
	switch hint {
	case "o:scope", "^o", "󰉋", "scope":
		return "ctrl-o"
	case "s:sort", "^s", "󰒺", "sort":
		return "ctrl-s"
	case "l:lang", "^l", "󰅩", "lang":
		return "ctrl-l"
	case "x:type", "^x", "󰈙", "type":
		return "ctrl-x"
	case "r:reload", "^r", "󰑓", "reload":
		return "ctrl-r"
	case "v:readme", "^v", "", "readme":
		return "ctrl-v"
	default:
		return ""
	}
}

// ResolveClickFooterAction maps an fzf click-footer word or 1-based column to a trigger(...) action.
func ResolveClickFooterAction(user string, includeReadme bool, word, column string) string {
	hints := interactiveKeyHints(user, includeReadme)
	trimmedWord := strings.TrimSpace(word)
	if trimmedWord != "" {
		if key := footerHintKey(trimmedWord); key != "" {
			if user != "" && key == "ctrl-o" {
				return ""
			}
			if !includeReadme && key == "ctrl-v" {
				return ""
			}
			return "trigger(" + key + ")"
		}
	}

	col, err := strconv.Atoi(strings.TrimSpace(column))
	if err != nil || col <= 0 {
		return ""
	}
	start := 1
	for _, hint := range hints {
		end := start + len(hint) - 1
		if col >= start && col <= end {
			if key := footerHintKey(hint); key != "" {
				return "trigger(" + key + ")"
			}
		}
		start = end + 2 // single space separator
	}
	return ""
}

func loadReposForCycle(user, affiliations string) ([]Repo, error) {
	repos, err := LoadReposFromCacheForAffiliations(user, affiliations)
	if err == nil && len(repos) > 0 {
		return repos, nil
	}
	oldRefresh := RefreshCache
	RefreshCache = false
	repos, err = GetReposForAffiliations(user, affiliations)
	RefreshCache = oldRefresh
	return repos, err
}

func resetLanguageIfEmpty(user string, state InteractiveState) (InteractiveState, error) {
	if state.Language == "" {
		return state, nil
	}
	repos, err := loadReposForCycle(user, state.Affiliations)
	if err != nil {
		return state, err
	}
	if len(FilterRepositories(repos, state.RepoType, state.Language)) == 0 {
		state.Language = ""
	}
	return state, nil
}

func cycleInteractiveState(user, field string, state InteractiveState) (InteractiveState, error) {
	next := state
	switch strings.ToLower(strings.TrimSpace(field)) {
	case CycleFieldScope:
		if user != "" {
			return state, fmt.Errorf("scope toggle is only supported for the authenticated user, not %s", GetUserContext(user))
		}
		next.Affiliations = ToggleAffiliations(state.Affiliations)
		return resetLanguageIfEmpty(user, next)
	case CycleFieldSort:
		next.SortBy = NextSort(state.SortBy)
	case CycleFieldType:
		next.RepoType = NextRepoType(state.RepoType)
		return resetLanguageIfEmpty(user, next)
	case CycleFieldLanguage:
		repos, err := loadReposForCycle(user, state.Affiliations)
		if err != nil {
			return state, err
		}
		filteredByType := FilterRepositories(repos, state.RepoType, "")
		next.Language = NextLanguage(filteredByType, state.Language)
	default:
		return state, fmt.Errorf("unsupported cycle field %q (supported: %s, %s, %s, %s)",
			field, CycleFieldScope, CycleFieldSort, CycleFieldLanguage, CycleFieldType)
	}
	return next, nil
}
