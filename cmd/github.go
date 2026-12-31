package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

var ExecCommand = exec.Command

const graphQLReposQueryTemplate = `query($first: Int!, $endCursor: String) {
  viewer {
    repositories(
      first: $first
      after: $endCursor
      affiliations: [%s]
      orderBy: {field: UPDATED_AT, direction: DESC}
    ) {
      pageInfo {
        hasNextPage
        endCursor
      }
      nodes {
        name
        description
        url
        stargazerCount
        forkCount
        watchers { totalCount }
        issues(states: OPEN) { totalCount }
        owner { login }
        createdAt
        updatedAt
        diskUsage
        homepageUrl
        isFork
        isArchived
        isPrivate
        isTemplate
        repositoryTopics(first: 20) { nodes { topic { name } } }
        primaryLanguage { name }
      }
    }
  }
}`

type graphQLRepoNode struct {
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	URL            string    `json:"url"`
	StargazerCount int       `json:"stargazerCount"`
	ForkCount      int       `json:"forkCount"`
	Watchers       Count     `json:"watchers"`
	Issues         Count     `json:"issues"`
	Owner          Owner     `json:"owner"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
	DiskUsage      int       `json:"diskUsage"`
	HomepageURL    string    `json:"homepageUrl"`
	IsFork         bool      `json:"isFork"`
	IsArchived     bool      `json:"isArchived"`
	IsPrivate      bool      `json:"isPrivate"`
	IsTemplate     bool      `json:"isTemplate"`
	Topics         struct {
		Nodes []struct {
			Topic Topic `json:"topic"`
		} `json:"nodes"`
	} `json:"repositoryTopics"`
	PrimaryLanguage *Language `json:"primaryLanguage"`
}

type graphQLReposResponse struct {
	Data struct {
		Viewer struct {
			Repositories struct {
				PageInfo struct {
					HasNextPage bool   `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
				Nodes []graphQLRepoNode `json:"nodes"`
			} `json:"repositories"`
		} `json:"viewer"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

func (n graphQLRepoNode) toRepo() Repo {
	topics := make([]Topic, len(n.Topics.Nodes))
	for i, item := range n.Topics.Nodes {
		topics[i] = item.Topic
	}
	var lang Language
	if n.PrimaryLanguage != nil {
		lang = *n.PrimaryLanguage
	}
	return Repo{
		Name:            n.Name,
		Description:     n.Description,
		HTMLURL:         n.URL,
		StargazerCount:  n.StargazerCount,
		ForkCount:       n.ForkCount,
		Watchers:        n.Watchers,
		Issues:          n.Issues,
		Owner:           n.Owner,
		CreatedAt:       n.CreatedAt,
		UpdatedAt:       n.UpdatedAt,
		DiskUsage:       n.DiskUsage,
		HomepageURL:     n.HomepageURL,
		IsFork:          n.IsFork,
		IsArchived:      n.IsArchived,
		IsPrivate:       n.IsPrivate,
		IsTemplate:      n.IsTemplate,
		Topics:          topics,
		PrimaryLanguage: lang,
	}
}

// ValidateUsername ensures username is safe and follows GitHub rules
func ValidateUsername(username string) error {
	if username == "" {
		return nil
	}

	if len(username) > MaxUsernameLength {
		return fmt.Errorf("username too long: maximum %d characters allowed", MaxUsernameLength)
	}

	if len(username) < MinUsernameLength {
		return fmt.Errorf("username too short: minimum %d character required", MinUsernameLength)
	}

	if strings.ContainsAny(username, ";|&$`(){}[]<>\"'\\") {
		return fmt.Errorf("username contains invalid characters that could be unsafe")
	}

	if !usernameRegex.MatchString(username) {
		return fmt.Errorf("username format is invalid: must start and end with alphanumeric character, may contain hyphens and underscores")
	}

	return nil
}

// ValidateAffiliationsForUser validates affiliations and rejects non-owner affiliations for other users.
func ValidateAffiliationsForUser(user, affiliations string) ([]string, error) {
	parsed, err := ParseAffiliations(affiliations)
	if err != nil {
		return nil, err
	}
	if user != "" && IncludesNonOwnerAffiliation(parsed) {
		return nil, fmt.Errorf("affiliations (%s) are only supported for the authenticated user, not %s",
			FormatAffiliationsFlag(parsed), GetUserContext(user))
	}
	return parsed, nil
}

// GetRepos fetches repositories for a user using the configured affiliations.
func GetRepos(user string) ([]Repo, error) {
	return GetReposForAffiliations(user, Affiliations)
}

// GetReposForAffiliations fetches repositories with stale-while-revalidate caching isolated by affiliation.
func GetReposForAffiliations(user, affiliations string) ([]Repo, error) {
	if err := ValidateUsername(user); err != nil {
		return nil, fmt.Errorf("invalid username: %w", err)
	}
	parsed, err := ValidateAffiliationsForUser(user, affiliations)
	if err != nil {
		return nil, err
	}
	normalized := FormatAffiliationsFlag(parsed)

	if RefreshCache {
		return forceFetchReposForAffiliations(user, parsed, normalized)
	}

	if cacheUser, userErr := resolveCacheUser(user); userErr == nil {
		cachedRepos, loadErr := LoadReposFromCacheForAffiliations(cacheUser, normalized)
		if loadErr == nil && len(cachedRepos) > 0 {
			execFn := ExecCommand
			limit := parseRepoLimit()
			// Always rehydrate cache in background on startup for instant UI responsiveness
			go func(u, saveUser, aff string, parsedAff []string, run execFunc, repoLimit int) {
				ctx, cancel := context.WithTimeout(context.Background(), DefaultContextTimeout)
				defer cancel()
				if repos, err := fetchReposForValidated(ctx, u, parsedAff, run, repoLimit); err == nil {
					_ = SaveReposToCacheForAffiliations(saveUser, aff, repos)
				}
			}(user, cacheUser, normalized, parsed, execFn, limit)
			return cachedRepos, nil
		}
	}

	return forceFetchReposForAffiliations(user, parsed, normalized)
}

type execFunc func(name string, arg ...string) *exec.Cmd

func forceFetchReposForAffiliations(user string, parsed []string, normalized string) ([]Repo, error) {
	fmt.Fprintf(os.Stderr, "%s Loading repositories...\n", GetIcon("info"))

	ctx, cancel := context.WithTimeout(context.Background(), DefaultContextTimeout)
	defer cancel()
	repos, err := fetchReposForValidated(ctx, user, parsed, ExecCommand, parseRepoLimit())
	if err != nil {
		return nil, err
	}

	if err := SaveReposToCacheForAffiliations(user, normalized, repos); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: Failed to save repos to cache: %v\n", err)
	}

	return repos, nil
}

// GetReposWithContext fetches repositories with context support for cancellation.
func GetReposWithContext(ctx context.Context, user string) ([]Repo, error) {
	return GetReposWithAffiliationsContext(ctx, user, Affiliations)
}

// GetReposWithAffiliationsContext fetches repositories for the given user and affiliations.
func GetReposWithAffiliationsContext(ctx context.Context, user, affiliations string) ([]Repo, error) {
	if err := ValidateUsername(user); err != nil {
		return nil, fmt.Errorf("invalid username: %w", err)
	}
	parsed, err := ValidateAffiliationsForUser(user, affiliations)
	if err != nil {
		return nil, err
	}
	return fetchReposForValidated(ctx, user, parsed, ExecCommand, parseRepoLimit())
}

func fetchReposForValidated(ctx context.Context, user string, parsed []string, execFn execFunc, limit int) ([]Repo, error) {
	if user == "" && IncludesNonOwnerAffiliation(parsed) {
		return fetchReposGraphQL(ctx, parsed, execFn, limit)
	}

	return fetchReposCLI(ctx, user, execFn, limit)
}

func runGhCommandWithContext(ctx context.Context, execFn execFunc, args ...string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("operation cancelled: %w", err)
	}

	cmd := execFn("gh", args...)
	if len(cmd.Env) == 0 {
		cmd.Env = os.Environ()
	}
	cmd.Env = append(cmd.Env, "GH_PROMPT_DISABLED=1")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	select {
	case <-ctx.Done():
		if cmd.Process != nil {
			if killErr := cmd.Process.Kill(); killErr != nil && !errors.Is(killErr, os.ErrProcessDone) {
				fmt.Fprintf(os.Stderr, "Warning: Failed to kill process: %v\n", killErr)
			}
		}
		<-waitCh
		return nil, fmt.Errorf("operation cancelled: %w", ctx.Err())
	case err := <-waitCh:
		if err != nil {
			if exitError, ok := err.(*exec.ExitError); ok {
				exitError.Stderr = stderr.Bytes()
			}
			return nil, err
		}
		return stdout.Bytes(), nil
	}
}

func fetchReposCLI(ctx context.Context, user string, execFn execFunc, limit int) ([]Repo, error) {
	out, err := runGhCommandWithContext(ctx, execFn, buildRepoListArgs(user, limit)...)
	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("failed to fetch repositories for %s: %s", GetUserContext(user), string(exitError.Stderr))
		}
		if ctx.Err() != nil {
			return nil, err
		}
		return nil, fmt.Errorf("failed to execute gh repo list command: %w", err)
	}

	var repos []Repo
	if err := json.Unmarshal(out, &repos); err != nil {
		return nil, fmt.Errorf("failed to parse GitHub API response: %w", err)
	}

	return repos, nil
}

func parseRepoLimit() int {
	limitStr := config.Performance.RepoLimit
	if limitStr == "" {
		limitStr = DefaultRepoLimit
	}
	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 {
		fallback, _ := strconv.Atoi(DefaultRepoLimit)
		return fallback
	}
	return limit
}

func buildGraphQLReposArgs(affiliations []string, pageSize int, endCursor string) []string {
	enumValues := make([]string, len(affiliations))
	for i, aff := range affiliations {
		enumValues[i] = strings.ToUpper(aff)
	}
	query := fmt.Sprintf(graphQLReposQueryTemplate, strings.Join(enumValues, ", "))
	args := []string{
		"api", "graphql",
		"-f", "query=" + query,
		"-F", fmt.Sprintf("first=%d", pageSize),
	}
	if endCursor != "" {
		args = append(args, "-f", "endCursor="+endCursor)
	}
	return args
}

func fetchReposGraphQL(ctx context.Context, affiliations []string, execFn execFunc, limit int) ([]Repo, error) {
	var repos []Repo
	endCursor := ""

	for len(repos) < limit {
		pageSize := GraphQLPageSize
		if remaining := limit - len(repos); remaining < pageSize {
			pageSize = remaining
		}

		args := buildGraphQLReposArgs(affiliations, pageSize, endCursor)
		out, err := runGhCommandWithContext(ctx, execFn, args...)
		if err != nil {
			if exitError, ok := err.(*exec.ExitError); ok {
				return nil, fmt.Errorf("failed to fetch repositories for current user: %s", string(exitError.Stderr))
			}
			if ctx.Err() != nil {
				return nil, err
			}
			return nil, fmt.Errorf("failed to execute gh api graphql command: %w", err)
		}

		var resp graphQLReposResponse
		if err := json.Unmarshal(out, &resp); err != nil {
			return nil, fmt.Errorf("failed to parse GitHub GraphQL response: %w", err)
		}

		conn := resp.Data.Viewer.Repositories
		if len(resp.Errors) > 0 && len(conn.Nodes) == 0 {
			return nil, fmt.Errorf("GitHub GraphQL error: %s", resp.Errors[0].Message)
		}
		if len(conn.Nodes) == 0 {
			break
		}
		for _, node := range conn.Nodes {
			repos = append(repos, node.toRepo())
		}

		if !conn.PageInfo.HasNextPage || conn.PageInfo.EndCursor == "" {
			break
		}
		endCursor = conn.PageInfo.EndCursor
	}

	return repos, nil
}

// GetCurrentUsername fetches the current authenticated user's username
func GetCurrentUsername() (string, error) {
	cmd := ExecCommand("gh", "api", "user")
	if len(cmd.Env) == 0 {
		cmd.Env = os.Environ()
	}
	cmd.Env = append(cmd.Env, "GH_PROMPT_DISABLED=1")
	out, err := cmd.Output()
	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("gh api user failed: %s", string(exitError.Stderr))
		}
		return "", fmt.Errorf("failed to execute gh api user command: %w", err)
	}

	var user struct {
		Login string `json:"login"`
	}
	if err := json.Unmarshal(out, &user); err != nil {
		return "", fmt.Errorf("failed to parse user API response: %w", err)
	}

	return user.Login, nil
}

// DefaultReadmePreviewTTL is the default cache TTL for interactive README previews.
const DefaultReadmePreviewTTL = 1 * time.Hour

// ResolveReadmePreviewTTL returns the configured README cache TTL, defaulting to 1 hour.
func ResolveReadmePreviewTTL() time.Duration {
	if strings.TrimSpace(config.Performance.Cache.Readme) == "" {
		return DefaultReadmePreviewTTL
	}
	ttl, err := ParseTTL(config.Performance.Cache.Readme)
	if err != nil {
		return DefaultReadmePreviewTTL
	}
	return ttl
}

// GetReadme fetches README content for a repository with stale-while-revalidate caching.
func GetReadme(repoFullName string) (string, error) {
	readmeCacheTTL, err := ParseTTL(config.Performance.Cache.Readme)
	if err != nil {
		readmeCacheTTL = 24 * time.Hour
	}
	return GetReadmeWithTTL(repoFullName, readmeCacheTTL, false)
}

// GetReadmeWithTTL fetches README content using the given cache TTL.
// When syncRefresh is true, expired entries are refreshed synchronously (with stale fallback on error).
func GetReadmeWithTTL(repoFullName string, ttl time.Duration, syncRefresh bool) (string, error) {
	parts := strings.Split(repoFullName, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("invalid repository name format: %s", repoFullName)
	}
	user, repoName := parts[0], parts[1]

	cachePath, cacheErr := getReadmeCachePath(user, repoName)
	if cacheErr == nil {
		fresh := IsCacheValid(cachePath, ttl)
		content, loadErr := LoadReadmeFromCache(user, repoName)
		if loadErr == nil {
			if fresh {
				return content, nil
			}
			if !syncRefresh {
				go func(full, u, r string) {
					_, _ = fetchAndCacheReadme(full, u, r)
				}(repoFullName, user, repoName)
				return content, nil
			}
			refreshed, err := fetchAndCacheReadme(repoFullName, user, repoName)
			if err == nil {
				return refreshed, nil
			}
			// Offline or transient API error: fall back to stale cached README gracefully.
			return content, nil
		}
	}

	return fetchAndCacheReadme(repoFullName, user, repoName)
}

func fetchAndCacheReadme(repoFullName, user, repoName string) (string, error) {
	cmd := ExecCommand("gh", "api", fmt.Sprintf("repos/%s/readme", repoFullName), "-H", "Accept: application/vnd.github.v3.raw")
	if len(cmd.Env) == 0 {
		cmd.Env = os.Environ()
	}
	cmd.Env = append(cmd.Env, "GH_PROMPT_DISABLED=1")

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			errText := strings.TrimSpace(stderr.String())
			if strings.Contains(errText, "Not Found") || strings.Contains(errText, "404") {
				if saveErr := SaveReadmeToCache(user, repoName, ""); saveErr != nil {
					fmt.Fprintf(os.Stderr, "Warning: Failed to save empty README to cache: %v\n", saveErr)
				}
				return "", nil
			}
			if errText != "" {
				return "", fmt.Errorf("gh api failed (exit %d): %s", exitError.ExitCode(), firstLine(errText))
			}
			return "", fmt.Errorf("gh api failed (exit %d)", exitError.ExitCode())
		}
		return "", fmt.Errorf("failed to execute gh api command: %w", err)
	}

	content := stdout.String()
	if saveErr := SaveReadmeToCache(user, repoName, content); saveErr != nil {
		fmt.Fprintf(os.Stderr, "Warning: Failed to save README to cache: %v\n", saveErr)
	}

	return content, nil
}

func firstLine(s string) string {
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		return strings.TrimSpace(s[:idx])
	}
	return s
}

// RenderReadmePreview returns a formatted README preview or a clean message when unavailable.
func RenderReadmePreview(repoFullName string) string {
	content, err := GetReadmeWithTTL(repoFullName, ResolveReadmePreviewTTL(), true)
	if err != nil {
		return fmt.Sprintf("README unavailable for %s.\n(%s)\n", repoFullName, strings.TrimSpace(err.Error()))
	}
	if strings.TrimSpace(content) == "" {
		return fmt.Sprintf("No README found for %s.\n", repoFullName)
	}
	return FormatReadmeOutput(content)
}

// FormatReadmeOutput renders markdown with bat when installed, falling back to plain text.
func FormatReadmeOutput(content string) string {
	const maxLines = 400
	if lines := strings.Split(content, "\n"); len(lines) > maxLines {
		content = strings.Join(lines[:maxLines], "\n") + "\n"
	}
	if batPath, err := exec.LookPath("bat"); err == nil && batPath != "" {
		cmd := exec.Command(batPath, "--language=markdown", "--color=always", "--style=plain", "--paging=never", "--line-range=:400")
		cmd.Stdin = strings.NewReader(content)
		var out bytes.Buffer
		cmd.Stdout = &out
		if err := cmd.Run(); err == nil && out.Len() > 0 {
			return out.String()
		}
	}
	if strings.HasSuffix(content, "\n") {
		return content
	}
	return content + "\n"
}

// buildRepoListArgs builds command arguments for fetching repositories
func buildRepoListArgs(user string, limit int) []string {
	repoLimit := strconv.Itoa(limit)
	if limit <= 0 {
		repoLimit = DefaultRepoLimit
	}
	args := []string{"repo", "list", "--limit", repoLimit, "--json", JSONFields}
	if user != "" {
		args = append(args, user)
	}
	return args
}

// GetUserContext returns user context string for error messages
func GetUserContext(user string) string {
	if user != "" {
		return fmt.Sprintf("user '%s'", user)
	}
	return "current user"
}
