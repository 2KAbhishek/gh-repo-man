<div align = "center">

<h1><a href="https://github.com/2kabhishek/gh-repo-man">gh-repo-man</a></h1>

<a href="https://github.com/2KAbhishek/gh-repo-man/blob/main/LICENSE">
<img alt="License" src="https://img.shields.io/github/license/2kabhishek/gh-repo-man?style=flat&color=eee&label="> </a>

<a href="https://github.com/2KAbhishek/gh-repo-man/graphs/contributors">
<img alt="People" src="https://img.shields.io/github/contributors/2kabhishek/gh-repo-man?style=flat&color=ffaaf2&label=People"> </a>

<a href="https://github.com/2KAbhishek/gh-repo-man/stargazers">
<img alt="Stars" src="https://img.shields.io/github/stars/2kabhishek/gh-repo-man?style=flat&color=98c379&label=Stars"></a>

<a href="https://github.com/2KAbhishek/gh-repo-man/network/members">
<img alt="Forks" src="https://img.shields.io/github/forks/2kabhishek/gh-repo-man?style=flat&color=66a8e0&label=Forks"> </a>

<a href="https://github.com/2KAbhishek/gh-repo-man/watchers">
<img alt="Watches" src="https://img.shields.io/github/watchers/2kabhishek/gh-repo-man?style=flat&color=f5d08b&label=Watches"> </a>

<a href="https://github.com/2KAbhishek/gh-repo-man/pulse">
<img alt="Last Updated" src="https://img.shields.io/github/last-commit/2kabhishek/gh-repo-man?style=flat&color=e06c75&label="> </a>

<h3>Manage GitHub Repositories with Ease 📦🚀</h3>

<figure>
  <img src="docs/images/screenshot.png" alt="tdo.nvim in action">
  <br/>
  <figcaption>gh-repo-man in action</figcaption>
</figure>

</div>

gh-repo-man is a GitHub CLI extension that allows developers to browse, clone, and work with multiple repositories interactively.

## ✨ Features

- Browse and clone GitHub repositories interactively using fuzzy finder (fzf) with live preview.
- Filter repositories by language, type (archived, forked, private, template), and sort by various criteria.
- Clone multiple repositories concurrently with configurable performance limits and progress indicators.
- Seamless integration with [tmux-tea](https://github.com/2kabhishek/tmux-tea) and editors for instant workspace setup after cloning.
- Smart caching system with configurable TTL to minimize API calls and improve performance.
- Fully customizable icons and UI elements with hierarchical YAML configuration support.
- Comprehensive repository details including stars, forks, issues, languages, and README preview.

## ⚡ Setup

### ⚙️ Requirements

- `gh` CLI >= 2.0.0
- `fzf` for interactive browsing (`0.77+` enables split Metadata/README preview, clickable footer, and persistent `--multi` tracking across reloads)
- `bat` (optional) for syntax-highlighted Markdown README previews
- Go >= 1.19 (for building from source)

### 💻 Installation

#### Via GitHub CLI Extensions

```bash
gh extension install 2KAbhishek/gh-repo-man
gh repo-man [flags]
```

#### From Source

```bash
git clone https://github.com/2KAbhishek/gh-repo-man
cd gh-repo-man
go build -o gh-repo-man main.go
gh extension install .
gh repo-man [flags]
```

## ⚙️ Configuration

gh-repo-man uses a YAML configuration file at `~/.config/gh-repo-man/config.yml` (or specify custom path with `--config`).

See [`example-config.yml`](./example-config.yml) for comprehensive configuration options with detailed comments covering repository settings, UI customization, performance tuning, and integrations.

## 🚀 Usage

The tool can be used in two ways:

```bash
### As a GitHub CLI Extension (Recommended)
gh repo-man [flags]
### As a Standalone Binary
gh-repo-man [flags]
```

### Flags

```
  -a, --affiliations string   Filter by repository affiliations (owner, collaborator, organization_member, or all)
  -c, --config string         Path to configuration file
  -d, --dir string            Directory where repositories will be cloned (overrides config)
  -h, --help                  Help for repo-man
  -l, --language string       Filter by primary language
  -r, --refresh               Force refresh repositories from GitHub, bypassing cache
  -s, --sort string           Sort repositories by (created, forks, issues, language, name, pushed, size, stars, updated)
  -t, --type string           Filter by repository type (archived, forked, private, template)
  -u, --user string           Browse repositories for a specific user
```

### Examples

```bash
# Browse your own repositories (as gh extension)
gh repo-man

# Browse your own repositories (standalone)
gh-repo-man

# Browse all repositories (owned, collaborator, and organization member)
gh repo-man --affiliations all

# Browse collaborator repositories only
gh repo-man -a collaborator

# Browse owned and collaborator repositories
gh repo-man -a owner,collaborator

# Browse another user's repositories
gh repo-man --user torvalds

# Force refresh repositories from GitHub, bypassing cache
gh repo-man --refresh

# Filter by language and sort by stars
gh repo-man --language go --sort stars

# Browse private repositories only
gh repo-man --type private

# Use custom config file
gh repo-man --config ~/my-config.yml

# Clone to current directory
gh repo-man --dir .

# Clone to a specific directory
gh repo-man --dir ~/workspace/projects
```

### Navigation

- Use arrow keys to navigate through repositories
- Press `Tab` or `Shift+Tab` to select multiple repositories
- Press `Ctrl+o` to toggle between `owner` and `all` repositories (when browsing your own repos)
- Press `Ctrl+s` to cycle sort order (`updated`, `stars`, `name`, `created`, `forks`, `issues`, `size`, `language`)
- Press `Ctrl+l` to cycle primary language filter (from available repositories)
- Press `Ctrl+x` to cycle repository type filter (`all`, `private`, `forked`, `archived`, `template`)
- Press `Ctrl+r` to refresh the repository list live from GitHub (`reload-sync` on `fzf 0.77+`)
- Press `Ctrl+v` to toggle the secondary README preview pane (`fzf 0.77+`)
- Press `Enter` to clone selected repositories
- View repository metadata in the primary preview pane and cached README content in the secondary pane (`fzf 0.77+`)
- Click shortcuts in the footer (`o:scope`, `s:sort`, `l:lang`, `x:type`, `r:reload`, `v:readme`) on `fzf 0.77+`

> Note: When browsing collaborator or organization repositories, entries are displayed as `owner/name` to avoid name collisions. Keep `per_user_dir: true` (the default) so identically named repositories clone into separate subdirectories.
>
> Note: README previews are cached under `${XDG_CACHE_HOME:-$HOME/.cache}/gh-repo-man/readmes/` (controlled by `performance.cache.readme`, defaulting to `1h` when unset). On `fzf 0.77+`, set `ui.show_readme_in_preview: false` if you previously enabled it to avoid duplicating the README in the Metadata pane. On `fzf 0.77+`, `--track --id-nth=1` preserves your cursor and `--multi` selections across sort, filter, and refresh reloads. Default highlight colors (`hl:reverse,hl+:bold:reverse,selected-hl:reverse`) are only applied when neither `FZF_DEFAULT_OPTS` nor `FZF_DEFAULT_OPTS_FILE` sets `--color`.

## 🏗️ What's Next

Planning to add repository management features like creating, archiving, and updating repositories.

### ✅ To-Do

You tell me! Open an issue or PR with your ideas.

## 🧑‍💻 Behind The Code

### 🌈 Inspiration

gh-repo-man was inspired by [octohub.nvim](https://github.com/2kabhishek/octohub.nvim), I wanted to create a standalone CLI tool that could be used independently of Neovim, while still providing a similar interactive experience for managing GitHub repositories.

### 💡 Challenges/Learnings

- The main challenges were implementing proper context cancellation for concurrent operations and handling GitHub API rate limits
- I learned about Go's context package, concurrent programming patterns, and effective CLI tool design

### 🧰 Tooling

- [dots2k](https://github.com/2kabhishek/dots2k) — Dev Environment
- [nvim2k](https://github.com/2kabhishek/nvim2k) — Personalized Editor
- [sway2k](https://github.com/2kabhishek/sway2k) — Desktop Environment
- [qute2k](https://github.com/2kabhishek/qute2k) — Personalized Browser

### 🔍 More Info

- [GitHub CLI](https://github.com/cli/cli) — GitHub's official CLI tool
- [fzf](https://github.com/junegunn/fzf) — Command-line fuzzy finder
- [Cobra](https://github.com/spf13/cobra) — CLI framework for Go

<hr>

<div align="center">

<strong>⭐ hit the star button if you found this useful ⭐</strong><br>

<a href="https://github.com/2KAbhishek/gh-repo-man">Source</a>
| <a href="https://2kabhishek.github.io/blog" target="_blank">Blog </a>
| <a href="https://twitter.com/2kabhishek" target="_blank">Twitter </a>
| <a href="https://linkedin.com/in/2kabhishek" target="_blank">LinkedIn </a>
| <a href="https://2kabhishek.github.io/links" target="_blank">More Links </a>
| <a href="https://2kabhishek.github.io/projects" target="_blank">Other Projects </a>

</div>
