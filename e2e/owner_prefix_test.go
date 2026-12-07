package e2e

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// envPrefix is a prefix neither user profile has in config.toml,
// so a branch carrying it can only come from GROVE_OWNER_PREFIX.
const envPrefix = "drive-carol"

// ownerPrefixVar mirrors config.OwnerPrefixEnv; the e2e tests drive the compiled gw and import no grove package.
const ownerPrefixVar = "GROVE_OWNER_PREFIX"

func (e *env) configPrefix() string {
	return "owner_prefix = " + strconv.Quote(e.user.ownerPrefix) + "\n"
}

// ownerPrefixEntries returns the GROVE_OWNER_PREFIX entries of the environment gw runs with.
func (e *env) ownerPrefixEntries() []string {
	var seen []string
	for _, kv := range e.cmdEnv() {
		if strings.HasPrefix(kv, ownerPrefixVar+"=") {
			seen = append(seen, kv)
		}
	}
	return seen
}

func (e *env) readConfig() string {
	e.t.Helper()
	data, err := os.ReadFile(filepath.Join(e.groveDir, "config.toml"))
	if err != nil {
		e.t.Fatalf("read config.toml: %v", err)
	}
	return string(data)
}

func TestOwnerPrefixFromEnvironmentWinsOverConfig(t *testing.T) {
	forEachUser(t, func(t *testing.T, env *env) {
		env.createRepo("svc-auth")
		env.init()
		env.writeConfig(env.configPrefix())
		env.setEnv(ownerPrefixVar, envPrefix)
		env.mustGW("create", "login", "--repos", "svc-auth")
		ws := env.showWorkspace("login")
		if ws.Branch != "drive-carol/login" {
			t.Fatalf("branch = %q, want drive-carol/login", ws.Branch)
		}
		if got := env.currentBranch(filepath.Join(ws.Path, "svc-auth")); got != "drive-carol/login" {
			t.Fatalf("worktree branch = %q, want drive-carol/login", got)
		}
	})
}

func TestOwnerPrefixFromEnvironmentWithoutConfig(t *testing.T) {
	forEachUser(t, func(t *testing.T, env *env) {
		env.createRepo("svc-auth")
		env.init()
		env.setEnv(ownerPrefixVar, envPrefix)
		env.mustGW("create", "login", "--repos", "svc-auth")
		if got := env.showWorkspace("login").Branch; got != "drive-carol/login" {
			t.Fatalf("branch = %q, want drive-carol/login", got)
		}
	})
}

func TestEmptyOwnerPrefixEnvironmentFallsBackToConfig(t *testing.T) {
	forEachUser(t, func(t *testing.T, env *env) {
		env.createRepo("svc-auth")
		env.init()
		env.writeConfig(env.configPrefix())
		env.setEnv(ownerPrefixVar, "")
		env.mustGW("create", "login", "--repos", "svc-auth")
		if got, want := env.showWorkspace("login").Branch, env.user.ownerPrefix+"/login"; got != want {
			t.Fatalf("branch = %q, want %q", got, want)
		}
	})
}

func TestOwnerPrefixEnvironmentYieldsToBranchFlag(t *testing.T) {
	forEachUser(t, func(t *testing.T, env *env) {
		env.createRepo("svc-auth")
		env.init()
		env.writeConfig(env.configPrefix())
		env.setEnv(ownerPrefixVar, envPrefix)
		env.mustGW("create", "login", "--branch", "review/login", "--repos", "svc-auth")
		if got := env.showWorkspace("login").Branch; got != "review/login" {
			t.Fatalf("branch = %q, want review/login", got)
		}
	})
}

func TestOwnerPrefixEnvironmentDoesNotSatisfyTrack(t *testing.T) {
	forEachUser(t, func(t *testing.T, env *env) {
		env.createRepo("svc-auth")
		env.init()
		env.setEnv(ownerPrefixVar, envPrefix)
		res := env.gw("create", "login", "--track", "--repos", "svc-auth").mustFail(t)
		env.requireContains(res.combined(), "--track requires --branch", "track branch error")
		env.requireMissing(env.wsDir)
	})
}

func TestOwnerPrefixEnvironmentLeavesTrackedBranch(t *testing.T) {
	forEachUser(t, func(t *testing.T, env *env) {
		origin := env.createBareOrigin("pr-svc-origin.git")
		repo := filepath.Join(env.reposDir, "pr-svc")
		env.git(env.home, "clone", "-q", env.remoteURL(origin), repo)
		env.writeFile(filepath.Join(repo, "README.md"), "base\n")
		env.git(repo, "add", ".")
		env.git(repo, "commit", "-q", "-m", "initial")
		env.git(repo, "push", "-q", "origin", "HEAD")
		env.pushRemoteBranch(repo, "feat/pr-head", "pr-marker.txt")
		env.init()
		env.writeConfig(env.configPrefix())
		env.setEnv(ownerPrefixVar, envPrefix)
		env.mustGW("create", "pr-ws", "--repos", "pr-svc", "--branch", "feat/pr-head", "--track")
		if got := env.showWorkspace("pr-ws").Branch; got != "feat/pr-head" {
			t.Fatalf("branch = %q, want feat/pr-head", got)
		}
		if got := env.upstream(env.worktree("pr-ws", "pr-svc")); got != "origin/feat/pr-head" {
			t.Fatalf("upstream = %q, want origin/feat/pr-head", got)
		}
	})
}

func TestOwnerPrefixEnvironmentIgnoredWithNoHooks(t *testing.T) {
	forEachUser(t, func(t *testing.T, env *env) {
		env.createRepo("svc-auth")
		env.init()
		env.writeConfig(env.configPrefix())
		env.setEnv(ownerPrefixVar, envPrefix)
		env.mustGW("--no-hooks", "create", "review", "--repos", "svc-auth")
		if got := env.showWorkspace("review").Branch; got != "review" {
			t.Fatalf("branch with hooks disabled = %q, want review", got)
		}
	})
}

func TestResolveBranchHookSeesOwnerPrefixFromEnvironment(t *testing.T) {
	forEachUser(t, func(t *testing.T, env *env) {
		env.createRepo("svc-auth")
		env.init()
		env.writeConfig(env.configPrefix() + "[hooks]\nresolve_branch = \"echo {branch}-hooked\"\n")
		env.setEnv(ownerPrefixVar, envPrefix)
		env.mustGW("create", "login", "--repos", "svc-auth")
		if got := env.showWorkspace("login").Branch; got != "drive-carol/login-hooked" {
			t.Fatalf("branch = %q, want drive-carol/login-hooked", got)
		}
	})
}

func TestMissingOwnerPrefixErrorNamesEnvironmentVariable(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*env)
	}{
		{"unset", func(*env) {}},
		{"empty", func(e *env) { e.setEnv(ownerPrefixVar, "") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			forEachUser(t, func(t *testing.T, env *env) {
				env.createRepo("svc-auth")
				env.init()
				tc.setup(env)
				res := env.gw("create", "login", "--repos", "svc-auth").mustFail(t)
				env.requireContains(res.combined(), ownerPrefixVar, "environment variable")
				env.requireContains(res.combined(), "owner_prefix", "config key")
				env.requireContains(res.combined(), "--branch", "explicit branch alternative")
				env.requireMissing(env.wsDir)
			})
		})
	}
}

// TestOwnerPrefixFromEnvironmentNeverReachesConfig checks that every command writing config.toml back
// keeps the file's own owner_prefix.
func TestOwnerPrefixFromEnvironmentNeverReachesConfig(t *testing.T) {
	for _, tc := range []struct {
		name         string
		extraConfig  string
		args         func(*env) []string
		wantInConfig string
	}{
		{"preset add", "", func(*env) []string { return []string{"preset", "add", "backend", "--repos", "svc-auth"} }, "backend"},
		{"preset remove", "[presets.backend]\nrepos = [\"svc-auth\"]\n[presets.frontend]\nrepos = [\"svc-auth\"]\n",
			func(*env) []string { return []string{"preset", "remove", "backend"} }, "frontend"},
		{"add-dir", "", func(e *env) []string {
			extra := filepath.Join(e.home, "more-repos")
			if err := os.MkdirAll(extra, 0o755); err != nil {
				e.t.Fatal(err)
			}
			return []string{"add-dir", extra}
		}, "more-repos"},
		{"remove-dir", "", func(e *env) []string { return []string{"remove-dir", e.reposDir} }, "repo_dirs = []"},
		{"init", "", func(e *env) []string {
			extra := filepath.Join(e.home, "init-repos")
			if err := os.MkdirAll(extra, 0o755); err != nil {
				e.t.Fatal(err)
			}
			return []string{"init", extra}
		}, "init-repos"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, configured := range []bool{true, false} {
				t.Run("owner_prefix="+strconv.FormatBool(configured), func(t *testing.T) {
					forEachUser(t, func(t *testing.T, env *env) {
						env.createRepo("svc-auth")
						env.init()
						prefix := ""
						if configured {
							prefix = env.configPrefix()
						}
						env.writeConfig(prefix + tc.extraConfig)
						env.setEnv(ownerPrefixVar, envPrefix)
						env.mustGW(tc.args(env)...)
						written := env.readConfig()
						env.requireContains(written, tc.wantInConfig, "config written by "+tc.name)
						env.requireNotContains(written, envPrefix, "config written by "+tc.name)
						if configured {
							env.requireContains(written, "owner_prefix = "+strconv.Quote(env.user.ownerPrefix), "kept owner_prefix")
						} else {
							env.requireNotContains(written, "owner_prefix", "config without owner_prefix")
						}
					})
				})
			}
		})
	}
}

// TestOwnerPrefixFromEnvironmentNeverReachesMigratedConfig covers Load, which rewrites a legacy repos_dir config
// on its own, before any command logic runs.
func TestOwnerPrefixFromEnvironmentNeverReachesMigratedConfig(t *testing.T) {
	forEachUser(t, func(t *testing.T, env *env) {
		env.createRepo("svc-auth")
		env.init()
		env.writeFile(filepath.Join(env.groveDir, "config.toml"),
			"repos_dir = "+strconv.Quote(env.reposDir)+"\n"+
				"workspace_dir = "+strconv.Quote(env.wsDir)+"\n"+
				env.configPrefix())
		env.setEnv(ownerPrefixVar, envPrefix)
		env.mustGW("preset", "list")
		written := env.readConfig()
		env.requireContains(written, "repo_dirs", "migrated config")
		env.requireNotContains(written, envPrefix, "migrated config")
		env.requireContains(written, "owner_prefix = "+strconv.Quote(env.user.ownerPrefix), "kept owner_prefix")
	})
}

// TestHarnessHidesOwnerPrefixFromParentEnvironment checks that gw does not see GROVE_OWNER_PREFIX
// from the parent, since agents run the suite in shells that export it.
func TestHarnessHidesOwnerPrefixFromParentEnvironment(t *testing.T) {
	t.Setenv(ownerPrefixVar, "leak")
	forEachUser(t, func(t *testing.T, env *env) {
		if seen := env.ownerPrefixEntries(); len(seen) != 0 {
			t.Fatalf("gw environment carries %q from the parent", seen)
		}
		env.createRepo("svc-auth")
		env.init()
		env.writeConfig(env.configPrefix())
		env.mustGW("create", "login", "--repos", "svc-auth")
		if got, want := env.showWorkspace("login").Branch, env.user.ownerPrefix+"/login"; got != want {
			t.Fatalf("branch = %q, want %q", got, want)
		}

		env.setEnv(ownerPrefixVar, envPrefix)
		if seen := env.ownerPrefixEntries(); len(seen) != 1 || seen[0] != ownerPrefixVar+"="+envPrefix {
			t.Fatalf("gw environment GROVE_OWNER_PREFIX entries = %q, want only the test's own", seen)
		}
	})
}
