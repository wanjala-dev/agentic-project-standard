// Package domain is doctor's core: the checks that say whether a repository meets the standard and how
// to fix what doesn't. It reads the repository only through the Repo port, so the checks are pure and
// can be tested against an in-memory repository.
package domain

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

// Repo is the repository being audited, read-only. Paths are slash-separated and relative to its root.
type Repo interface {
	IsFile(rel string) bool       // a regular file (following symlinks), like [ -f ]
	IsDir(rel string) bool        // a directory, like [ -d ]
	IsExecutable(rel string) bool // executable by this user, like [ -x ]
	OwnerExec(rel string) bool    // the owner's execute bit is set, like find -perm -u+x
	Read(rel string) ([]byte, bool)
	Glob(pattern string) []string // the matches of a shell glob, in byte order
	Walk(rel string) []Entry      // everything under a directory, recursively, in byte order of the path
	InGit() bool                  // inside a git work tree
	Tracked(rel string) bool      // git ls-files --error-unmatch
	LsFiles() []string            // git ls-files, as git prints it
}

// Entry is one path Walk found.
type Entry struct {
	Path  string
	IsDir bool
}

// Kit is what doctor compares against: the standard's version and its current hook scripts.
type Kit interface {
	Version() string
	Hook(name string) ([]byte, bool) // starter/common/.claude/hooks/<name>
}

// Status of a check.
const (
	Pass = "pass"
	Fail = "fail"
	Warn = "warn"
	Skip = "skip"
)

// Check is one finding: what was checked, its status, what was found and how to fix it.
type Check struct {
	ID, Status, Detail, Fix string
}

// Report is the result of a doctor run.
type Report struct {
	StandardVersion string
	ProjectVersion  string
	Scaffolded      bool
	Lang            string
	IAC             string // "" for an app
	Profile         string
	Checks          []Check
}

// Count returns how many checks have a status.
func (r *Report) Count(status string) int {
	n := 0
	for _, c := range r.Checks {
		if c.Status == status {
			n++
		}
	}
	return n
}

func (r *Report) add(id, status, detail string, fix ...string) {
	c := Check{ID: id, Status: status, Detail: detail}
	if len(fix) > 0 {
		c.Fix = fix[0]
	}
	r.Checks = append(r.Checks, c)
}

// StampValue reads one value from .agentic-standard.json the way schema 1 readers do: the first line
// with "key": value, the value up to a quote or comma. A schema 2 stamp keeps schema 1's keys first on
// their own lines, so this keeps working on both.
func StampValue(stamp []byte, key string) string {
	re := regexp.MustCompile(`^.*"` + regexp.QuoteMeta(key) + `": *"?([^",]*)"?,?.*$`)
	for _, line := range strings.Split(string(stamp), "\n") {
		if m := re.FindStringSubmatch(line); m != nil {
			return m[1]
		}
	}
	return ""
}

func lines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func contains(r Repo, rel string, re *regexp.Regexp) bool {
	data, ok := r.Read(rel)
	return ok && re.Match(data)
}

var (
	unfilledRe    = regexp.MustCompile(`<(One paragraph|e\.g\.|name —|one command|Language \+|Add versions|Traps that)`)
	usesRe        = regexp.MustCompile(`uses: +[^ #]+@[^ #]+`)
	pinnedRe      = regexp.MustCompile(`@[0-9a-f]{40}$`)
	localUsesRe   = regexp.MustCompile(`uses: *\./`)
	latestRe      = regexp.MustCompile(`(image:|FROM|docker#[^:]*:).*:latest|image: *[a-z0-9./-]+ *$`)
	commentRe     = regexp.MustCompile(`^\s*#`)
	stageRe       = regexp.MustCompile(`(?i)^FROM .* AS ([A-Za-z0-9_.-]+).*`)
	userRe        = regexp.MustCompile(`(?m)^USER +([1-9][0-9]*)(:[0-9]+)? *$`)
	secretPathRe  = regexp.MustCompile(`(^|/)\.env($|\.)|\.pem$|(^|/)id_rsa`)
	exampleEnvRe  = regexp.MustCompile(`\.env\.(example|sample|template)$`)
	envIgnoreRe   = regexp.MustCompile(`(?m)^\.env`)
	agentsImport  = regexp.MustCompile(`@AGENTS.md`)
	checkShRe     = regexp.MustCompile(`scripts/check.sh`)
	defaultDenyRe = regexp.MustCompile(`name: default-deny`)
	backendRe     = regexp.MustCompile(`backend "`)
)

// files lists the files under the given paths, in order: a file as itself, a directory recursively.
func files(r Repo, paths ...string) []string {
	var out []string
	for _, p := range paths {
		switch {
		case r.IsDir(p):
			for _, e := range r.Walk(p) {
				if !e.IsDir {
					out = append(out, e.Path)
				}
			}
		case r.IsFile(p):
			out = append(out, p)
		}
	}
	return out
}

func isBinary(data []byte) bool { return strings.IndexByte(string(data), 0) >= 0 }

// Run audits a repository against the standard.
func Run(r Repo, kit Kit) *Report {
	rep := &Report{StandardVersion: kit.Version(), Profile: "service"}

	// ---- what kind of project is this? ------------------------------------------------------
	var ci string
	if stamp, ok := r.Read(".agentic-standard.json"); ok && r.IsFile(".agentic-standard.json") {
		rep.Scaffolded = true
		rep.Lang, rep.Profile, ci = StampValue(stamp, "lang"), StampValue(stamp, "profile"), StampValue(stamp, "ci")
		rep.ProjectVersion, rep.IAC = StampValue(stamp, "version"), StampValue(stamp, "iac")
	}
	if rep.IAC == "none" {
		rep.IAC = ""
	}
	appManifest := r.IsFile("pyproject.toml") || r.IsFile("package.json") || r.IsFile("go.mod") || r.IsFile("Cargo.toml") || r.IsFile("Gemfile")
	// An OpenTofu repo that wasn't scaffolded: a provider lock file in the root or a live/<env> root, and
	// no app manifest.
	if rep.IAC == "" && (rep.Lang == "" || rep.Lang == "none") && !appManifest &&
		(r.IsFile(".terraform.lock.hcl") || len(r.Glob("live/*/.terraform.lock.hcl")) > 0) {
		rep.IAC = "opentofu"
	}
	if rep.Lang == "" || rep.Lang == "none" {
		switch {
		case r.IsFile("pyproject.toml"):
			rep.Lang = "python"
		case r.IsFile("package.json"):
			rep.Lang = "typescript"
		case r.IsFile("go.mod"):
			rep.Lang = "go"
		case r.IsFile("Cargo.toml"):
			rep.Lang = "rust"
		case r.IsFile("Gemfile"):
			rep.Lang = "ruby"
		case rep.Lang == "":
			rep.Lang = "none"
		}
	}
	scaffold := "scaffold.sh --lang " + rep.Lang + " ."
	kind := rep.Lang
	if rep.IAC != "" {
		scaffold, kind = "scaffold.sh --iac "+rep.IAC+" .", "iac/"+rep.IAC
	}
	if rep.Scaffolded {
		rep.add("stamp", Pass, fmt.Sprintf("scaffolded from the standard v%s (%s, %s)", rep.ProjectVersion, kind, rep.Profile))
		if rep.ProjectVersion == rep.StandardVersion {
			rep.add("version", Pass, "up to date with the standard (v"+rep.StandardVersion+")")
		} else {
			rep.add("version", Warn, fmt.Sprintf("scaffolded from v%s; the standard is now v%s", rep.ProjectVersion, rep.StandardVersion),
				"Read the changelog, then re-run '"+scaffold+"' (it never overwrites, and leaves out the kit files you deleted) and merge the files it lists as skipped. Update \"version\" in .agentic-standard.json when done.")
		}
	} else {
		rep.add("stamp", Warn, "not scaffolded from the standard (no .agentic-standard.json); detected: "+kind,
			"Run '"+scaffold+"' in this repo. It only adds missing files and lists existing ones to merge by hand.")
	}

	agentChecks(r, rep, scaffold)
	gateChecks(r, rep, scaffold)
	guardChecks(r, rep, kit, scaffold)
	archChecks(r, rep, scaffold)
	dependencyChecks(r, rep)
	containerChecks(r, rep, scaffold)
	ciChecks(r, rep, ci)
	secretChecks(r, rep)
	return rep
}

func agentChecks(r Repo, rep *Report, scaffold string) {
	if agents, ok := r.Read("AGENTS.md"); ok && r.IsFile("AGENTS.md") {
		unfilled := 0
		for _, l := range lines(agents) {
			if unfilledRe.MatchString(l) {
				unfilled++
			}
		}
		if unfilled > 0 {
			rep.add("agents-md", Fail, fmt.Sprintf("AGENTS.md has %d unfilled placeholder(s)", unfilled), "Fill in what the project is, its commands, modules and invariants with facts about this repo.")
		} else {
			rep.add("agents-md", Pass, "AGENTS.md is present and filled in")
		}
		n := strings.Count(string(agents), "\n")
		if n > 150 {
			rep.add("agents-md-size", Warn, fmt.Sprintf("AGENTS.md is %d lines; long always-on instructions cost tokens and dilute the important rules", n), "Trim it to repo-specific facts; move enforcement into hooks, tests or CI.")
		} else {
			rep.add("agents-md-size", Pass, fmt.Sprintf("AGENTS.md is %d lines", n))
		}
	} else {
		rep.add("agents-md", Fail, "no AGENTS.md", "Run '"+scaffold+"', then fill in AGENTS.md.")
	}
	switch {
	case !r.IsFile("CLAUDE.md"):
		rep.add("claude-md", Pass, "no CLAUDE.md (Claude Code reads AGENTS.md directly)")
	case contains(r, "CLAUDE.md", agentsImport):
		rep.add("claude-md", Pass, "CLAUDE.md imports AGENTS.md")
	default:
		rep.add("claude-md", Warn, "CLAUDE.md doesn't import AGENTS.md, so the two can drift", "Start CLAUDE.md with the line '@AGENTS.md' and keep only Claude-specific notes below it.")
	}
}

func gateChecks(r Repo, rep *Report, scaffold string) {
	switch {
	case r.IsExecutable("scripts/check.sh"):
		rep.add("gate", Pass, "scripts/check.sh is present and executable")
	case r.IsFile("scripts/check.sh"):
		rep.add("gate", Fail, "scripts/check.sh is not executable", "chmod +x scripts/check.sh")
	default:
		rep.add("gate", Fail, "no scripts/check.sh (the single gate that git hooks, agents and CI run)", "Run '"+scaffold+"'.")
	}
	if r.IsExecutable("scripts/security.sh") && r.IsExecutable("scripts/install-tools.sh") {
		rep.add("security-scripts", Pass, "secret and dependency scanning scripts are present")
	} else {
		rep.add("security-scripts", Fail, "scripts/security.sh or scripts/install-tools.sh is missing", "Run '"+scaffold+"'.")
	}
	if r.IsExecutable(".tools/bin/gitleaks") {
		rep.add("tools", Pass, "pinned tools are installed (.tools/bin)")
	} else {
		rep.add("tools", Warn, "pinned tools are not installed on this machine", "Run scripts/install-tools.sh")
	}
	if r.IsFile(".git/hooks/pre-commit") && contains(r, ".git/hooks/pre-commit", regexp.MustCompile(`lefthook`)) {
		rep.add("git-hooks", Pass, "git hooks are enabled (lefthook)")
	} else {
		rep.add("git-hooks", Warn, "git hooks are not enabled on this machine", "Run scripts/install-tools.sh (it runs 'lefthook install').")
	}
}

func guardChecks(r Repo, rep *Report, kit Kit, scaffold string) {
	if r.IsFile(".claude/settings.json") {
		if contains(r, ".claude/settings.json", regexp.MustCompile(`block_push_to_main.sh`)) && contains(r, ".claude/settings.json", regexp.MustCompile(`block_sensitive_writes.sh`)) {
			rep.add("guard-hooks", Pass, "guard hooks are wired in .claude/settings.json")
		} else {
			rep.add("guard-hooks", Fail, ".claude/settings.json doesn't run the guard hooks", "Merge the hooks block from the standard's starter/common/.claude/settings.json.")
		}
		if contains(r, ".claude/settings.json", regexp.MustCompile(`"deny"`)) && contains(r, ".claude/settings.json", regexp.MustCompile(`Read\(.env`)) {
			rep.add("permissions", Pass, "permission rules deny reading .env files")
		} else {
			rep.add("permissions", Fail, "no permission rules denying .env reads and force pushes", "Merge the permissions block from the standard's starter/common/.claude/settings.json.")
		}
	} else {
		rep.add("guard-hooks", Fail, "no .claude/settings.json (agent hooks and permission rules)", "Run '"+scaffold+"'.")
	}
	var missing, stale string
	for _, h := range []string{"_lib.sh", "block_push_to_main.sh", "block_sensitive_writes.sh"} {
		p := ".claude/hooks/" + h
		if !r.IsFile(p) {
			missing += " " + h
			continue
		}
		want, ok := kit.Hook(h)
		got, _ := r.Read(p)
		if ok && string(got) != string(want) {
			stale += " " + h
		}
	}
	switch {
	case missing != "":
		rep.add("hook-files", Fail, "missing hook scripts:"+missing, "Run '"+scaffold+"'.")
	case stale != "":
		rep.add("hook-files", Warn, "hook scripts differ from the standard's current version:"+stale, "If you didn't change them on purpose, copy the current ones from the standard's starter/common/.claude/hooks/.")
	default:
		rep.add("hook-files", Pass, "hook scripts match the standard")
	}
	var nonexec string
	if r.IsDir(".claude/hooks") {
		for _, e := range r.Walk(".claude/hooks") {
			name := path.Base(e.Path)
			if ok, _ := path.Match("*.sh", name); ok && name != "_lib.sh" && !r.OwnerExec(e.Path) {
				nonexec += e.Path + " "
			}
		}
	}
	if nonexec != "" {
		rep.add("hook-exec", Fail, "hook scripts are not executable: "+nonexec, "chmod +x .claude/hooks/*.sh")
	}
}

func archChecks(r Repo, rep *Report, scaffold string) {
	switch {
	case rep.Profile == "prototype":
		rep.add("arch-tests", Skip, "prototype profile: architecture tests not required")
	case rep.IAC != "": // for infrastructure, the policy checks are the architecture tests
		if len(r.Glob("policy/*.rego")) > 0 {
			rep.add("arch-tests", Pass, "policy checks are present (policy/*.rego, run by scripts/check.sh policy)")
		} else {
			rep.add("arch-tests", Fail, "no policy checks (policy/*.rego)", "Run '"+scaffold+"' to add the standard's Rego checks, then fix what they report.")
		}
	default:
		dir := map[string]string{
			"python": "tests/architecture", "typescript": "tests/architecture", "go": "internal/architecture",
			"rust": "crates/architecture", "ruby": "test/architecture",
		}[rep.Lang]
		switch {
		case dir == "":
			rep.add("arch-tests", Warn, "no language stack detected, so no architecture tests to check", "See the standard's architecture-tests.md for how to write them for your stack.")
		case r.IsDir(dir):
			rep.add("arch-tests", Pass, "architecture tests are present ("+dir+")")
		default:
			rep.add("arch-tests", Fail, "no architecture tests ("+dir+")", "Run '"+scaffold+"' to add them, then fix what they report.")
		}
	}
}

func dependencyChecks(r Repo, rep *Report) {
	lock := map[string]string{"python": "uv.lock", "typescript": "package-lock.json", "rust": "Cargo.lock", "ruby": "Gemfile.lock"}[rep.Lang]
	switch {
	case rep.IAC != "": // every root commits its provider lock file; modules don't
		var roots []string
		for _, d := range append(dirGlob(r, "live/*/"), "bootstrap", ".") {
			for _, tf := range r.Glob(join(d, "*.tf")) {
				if contains(r, tf, backendRe) {
					roots = append(roots, d)
					break
				}
			}
		}
		var missing string
		for _, d := range roots {
			f := join(d, ".terraform.lock.hcl")
			switch {
			case !r.IsFile(f):
				missing += " " + f + " (missing)"
			case r.InGit() && !r.Tracked(f):
				missing += " " + f + " (not committed)"
			}
		}
		switch {
		case len(roots) == 0:
			rep.add("lockfile", Warn, "no OpenTofu roots with a backend found", "Each root (live/<env>/) needs a backend block and a committed .terraform.lock.hcl.")
		case missing != "":
			rep.add("lockfile", Fail, "provider lock files:"+missing, "Run 'tofu -chdir=<root> providers lock -platform=linux_amd64 -platform=linux_arm64 -platform=darwin_arm64 -platform=darwin_amd64' and commit the file.")
		default:
			rep.add("lockfile", Pass, "every root commits .terraform.lock.hcl (scripts/check.sh lockfile checks the platforms)")
		}
	case lock != "":
		alt := ""
		if rep.Lang == "typescript" {
			if r.IsFile("pnpm-lock.yaml") {
				alt = "pnpm-lock.yaml"
			}
			if r.IsFile("yarn.lock") {
				alt = "yarn.lock"
			}
		}
		if rep.Lang == "python" && r.IsFile("poetry.lock") {
			alt = "poetry.lock"
		}
		if !r.IsFile(lock) && alt == "" {
			rep.add("lockfile", Fail, "no lockfile ("+lock+")", "Create it (python: uv lock; typescript: npm install; ruby: bundle lock) and commit it.")
			break
		}
		f := alt
		if r.IsFile(lock) {
			f = lock
		}
		if r.Tracked(f) || !r.InGit() {
			rep.add("lockfile", Pass, "lockfile is committed ("+f+")")
		} else {
			rep.add("lockfile", Fail, f+" exists but is not committed", "git add "+f)
		}
	}
	if r.IsDir(".github/workflows") {
		seen := map[string]bool{}
		var unpinned []string
		for _, f := range files(r, ".github/workflows") {
			data, _ := r.Read(f)
			if isBinary(data) {
				continue
			}
			for _, l := range lines(data) {
				for _, u := range usesRe.FindAllString(l, -1) {
					if !pinnedRe.MatchString(u) && !localUsesRe.MatchString(u) && !seen[u] {
						seen[u] = true
						unpinned = append(unpinned, u)
					}
				}
			}
		}
		sort.Strings(unpinned)
		if len(unpinned) > 0 {
			rep.add("actions-pinned", Fail, "GitHub Actions not pinned by commit SHA: "+strings.Join(unpinned, " ")+" ", "Pin each action to a full commit SHA with the version in a comment (uses: org/action@<sha> # v1.2.3).")
		} else {
			rep.add("actions-pinned", Pass, "GitHub Actions are pinned by commit SHA")
		}
	}
	var latest []string
	targets := append(append(append(r.Glob("Dockerfile*"), r.Glob("docker-compose*.yml")...), r.Glob("compose*.yml")...), ".gitlab-ci.yml", ".buildkite")
	for _, f := range files(r, targets...) {
		data, _ := r.Read(f)
		if isBinary(data) {
			continue
		}
		for i, l := range lines(data) {
			if latestRe.MatchString(l) && !commentRe.MatchString(l) && len(latest) < 3 {
				latest = append(latest, fmt.Sprintf("%s:%d:%s ", f, i+1, l))
			}
		}
	}
	if len(latest) > 0 {
		rep.add("no-latest", Fail, "unpinned or :latest container image: "+strings.Join(latest, ""), "Pin an exact tag (and a digest for images you execute).")
	} else {
		rep.add("no-latest", Pass, "no :latest container images")
	}
}

func containerChecks(r Repo, rep *Report, scaffold string) {
	switch {
	case r.IsFile("Dockerfile"):
		data, _ := r.Read("Dockerfile")
		stages := map[string]bool{"scratch": true}
		var froms []string
		for _, l := range lines(data) {
			if m := stageRe.FindStringSubmatch(l); m != nil {
				stages[m[1]] = true
			}
			if strings.HasPrefix(l, "FROM ") {
				if f := strings.Fields(l); len(f) > 1 {
					froms = append(froms, f[1])
				}
			}
		}
		seen := map[string]bool{}
		var nodigest []string
		for _, img := range froms {
			if !strings.Contains(img, "@sha256:") && !stages[img] && !seen[img] {
				seen[img] = true
				nodigest = append(nodigest, img)
			}
		}
		sort.Strings(nodigest)
		if len(nodigest) > 0 {
			rep.add("images-pinned", Warn, "Dockerfile base images without a digest: "+strings.Join(nodigest, " ")+" ", "Pin each FROM by tag and digest (docker buildx imagetools inspect <image:tag> prints it); the update bot bumps both.")
		} else {
			rep.add("images-pinned", Pass, "Dockerfile base images are pinned by digest")
		}
		if userRe.Match(data) {
			rep.add("image-user", Pass, "the image runs as a numeric non-root user")
		} else {
			rep.add("image-user", Fail, "the Dockerfile doesn't end with a numeric non-root USER", "Add 'USER 65532:65532' (or the base image's numeric non-root uid) so Kubernetes can enforce runAsNonRoot.")
		}
	case r.IsFile("encore.app.json"):
		rep.add("container", Pass, "Encore builds the service image (encore build docker; base image in encore.service.json)")
	case rep.Lang != "none":
		rep.add("container", Warn, "no Dockerfile", "Re-run '"+scaffold+"' to add the stack's Dockerfile and docs/runbooks/runtime.md.")
	}
	if r.IsDir("deploy/k8s") {
		deny := false
		for _, f := range files(r, "deploy/k8s") {
			if contains(r, f, defaultDenyRe) {
				deny = true
				break
			}
		}
		if deny {
			rep.add("netpol", Pass, "Kubernetes manifests start from a default-deny NetworkPolicy")
		} else {
			rep.add("netpol", Warn, "no default-deny NetworkPolicy under deploy/k8s", "Add one (see the standard's starter/deploy-k8s/deploy/k8s/base/networkpolicy.yaml) and allow traffic explicitly.")
		}
	}
	if r.IsFile(".github/dependabot.yml") || r.IsFile("renovate.json") || r.IsFile(".renovaterc") || r.IsFile(".renovaterc.json") {
		rep.add("update-bot", Pass, "a dependency update bot is configured")
	} else {
		rep.add("update-bot", Warn, "no dependency update bot configured (pins without updates go stale)", "Add .github/dependabot.yml (GitHub) or renovate.json (anywhere).")
	}
}

func ciChecks(r Repo, rep *Report, ci string) {
	var ciFiles []string
	for _, p := range []string{".github/workflows/*.yml", ".github/workflows/*.yaml"} {
		ciFiles = append(ciFiles, r.Glob(p)...)
	}
	for _, f := range []string{".gitlab-ci.yml", ".buildkite/pipeline.yml"} {
		if r.IsFile(f) || r.IsDir(f) {
			ciFiles = append(ciFiles, f)
		}
	}
	runsGate := false
	for _, f := range ciFiles {
		if contains(r, f, checkShRe) {
			runsGate = true
		}
	}
	switch {
	case len(ciFiles) == 0 && ci == "none":
		rep.add("ci", Warn, "no CI config (scaffolded with --ci none)", "Make sure your pipeline runs scripts/check.sh.")
	case len(ciFiles) == 0:
		rep.add("ci", Fail, "no CI pipeline found", "Re-run the scaffold with --ci github|gitlab|buildkite, or call scripts/check.sh from your pipeline.")
	case runsGate:
		rep.add("ci", Pass, "CI runs scripts/check.sh")
	default:
		rep.add("ci", Fail, "CI doesn't run scripts/check.sh, so it can pass while the local gate fails", "Call scripts/check.sh from your pipeline (see the standard's ci/ templates).")
	}
}

func secretChecks(r Repo, rep *Report) {
	if r.IsFile(".gitignore") && contains(r, ".gitignore", envIgnoreRe) {
		rep.add("gitignore", Pass, ".gitignore covers .env files")
	} else {
		rep.add("gitignore", Fail, ".gitignore doesn't cover .env files", "Add '.env', '.env.*' and '!.env.example' to .gitignore.")
	}
	if !r.InGit() {
		return
	}
	var tracked []string
	for _, f := range r.LsFiles() {
		if secretPathRe.MatchString(f) && !exampleEnvRe.MatchString(f) && len(tracked) < 5 {
			tracked = append(tracked, f+" ")
		}
	}
	if len(tracked) > 0 {
		rep.add("tracked-secrets", Fail, "secret-shaped files are committed: "+strings.Join(tracked, ""), "Remove them from git (and history), rotate the secrets, and keep an .env.example instead.")
	} else {
		rep.add("tracked-secrets", Pass, "no secret-shaped files are committed")
	}
}

// dirGlob returns the directories a glob ending in "/" matches, without the slash.
func dirGlob(r Repo, pattern string) []string {
	var out []string
	for _, m := range r.Glob(strings.TrimSuffix(pattern, "/")) {
		if r.IsDir(m) {
			out = append(out, m)
		}
	}
	return out
}

func join(dir, name string) string {
	if dir == "." {
		return name
	}
	return dir + "/" + name
}
