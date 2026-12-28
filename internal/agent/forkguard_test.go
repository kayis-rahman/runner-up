package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/kunchenguid/runner-up/internal/config"
	"github.com/kunchenguid/runner-up/internal/testbin"
)

// Intent (README, "Pull requests from forks"): every place's runner starts
// the job only after its job-started hook allows it. The hook refuses a job
// from another repository's pull request, its follow-on run, a deleted fork's
// pull request and an event it cannot read, and allows every job from the
// repository itself. The events are GitHub payloads saved from a real fork's
// pull request, renamed (testdata/events).
//
// The rule is plain Go, so these tests run the fork-guard command in this
// process, as the hook's environment gives it the event; the hook tests run
// the hooks places give their runners.

func event(name string) string { return filepath.Join("testdata", "events", name) }

// runForkGuard runs the fork-guard command on the event file at path, named
// as the runner names it.
func runForkGuard(t *testing.T, path, name string) (code int, stdout, stderr string) {
	t.Helper()
	// Under GitHub Actions the test itself runs in a job whose event
	// variables would stand in for a missing one.
	t.Setenv("GITHUB_EVENT_PATH", path)
	t.Setenv("GITHUB_EVENT_NAME", name)
	var out, errOut strings.Builder
	code = RunForkGuard(&out, &errOut)
	return code, out.String(), errOut.String()
}

func TestForkGuardRefusesForeignJobs(t *testing.T) {
	for _, tc := range []struct{ event, why string }{
		{event("pull-request-521-fork.json"), "pull request from a-contributor/tool"},
		{event("pull-request-review-521-fork.json"), "pull request from a-contributor/tool"},
		{event("pull-request-521-deleted-fork.json"), "pull request from a deleted fork"},
		{event("workflow-run-fork.json"), "follow-on run of a-contributor/tool"},
		{event("garbage.txt"), "unreadable event file"},
		{event("array.json"), "unreadable event file"},
		{filepath.Join(t.TempDir(), "missing.json"), "no event file"},
		{"", "no event file"},
	} {
		code, _, stderr := runForkGuard(t, tc.event, "pull_request")
		if code == 0 {
			t.Errorf("%s: the guard allowed the job", tc.event)
			continue
		}
		if !strings.HasPrefix(stderr, "runner-up refuses this job: "+tc.why+".") {
			t.Errorf("%s: the guard refused without saying %q: %s", tc.event, tc.why, stderr)
		}
	}
}

func TestForkGuardAllowsTheRepositorysOwnJobs(t *testing.T) {
	for _, tc := range []struct{ event, name string }{
		{"pull-request-527-same-repo.json", "pull_request"},
		{"workflow-run-same-repo.json", "workflow_run"},
		{"push-main.json", "push"},
		{"release-published.json", "release"},
		{"workflow-dispatch.json", "workflow_dispatch"},
	} {
		code, stdout, stderr := runForkGuard(t, event(tc.event), tc.name)
		if code != 0 {
			t.Errorf("%s: the guard refused a job from this repository: %s", tc.event, stderr)
			continue
		}
		if want := "runner-up: " + tc.name + " job from this repository; allowed\n"; stdout != want {
			t.Errorf("%s: the guard said %q, want %q", tc.event, stdout, want)
		}
	}
}

// A JSON file with a second value after its object answers two ways; the
// guard refuses it rather than read only the first.
func TestForkGuardRefusesTrailingValues(t *testing.T) {
	b, err := os.ReadFile(event("push-main.json"))
	if err != nil {
		t.Fatal(err)
	}
	fork, err := os.ReadFile(event("pull-request-521-fork.json"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "two.json")
	if err := os.WriteFile(path, append(b, fork...), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runForkGuard(t, path, "push"); code == 0 || !strings.Contains(stderr, errUnreadableEvent.Error()) {
		t.Fatalf("the guard read only the first of two values: %d %s", code, stderr)
	}
}

// A job the guard refuses runs no step at all, on any place, always() steps
// and actions' pre scripts included: GitHub's runner runs those after a failed
// job-started hook, so the hook ends the runner's job process. The
// repository's own job goes on. Each place's own hook runs here as its runner
// would run it (runAsRunner), its guest paths pointed into a folder of this
// computer; a Linux place's bash hook is skipped on Windows, and a Windows
// place's PowerShell hook runs only there.
func TestRunnersHookRunsTheForkGuard(t *testing.T) {
	program := testbin.Build(t, "")
	for _, tc := range []struct {
		provider, guest string
	}{
		{provider: config.ProviderDocker},
		{provider: config.ProviderHost},
		{provider: config.ProviderKVM},
		{provider: config.ProviderTart},
		{provider: config.ProviderContainer},
		{provider: config.ProviderHyperV, guest: config.GuestLinux},
		{provider: config.ProviderHyperV, guest: config.GuestWindows},
		{provider: config.ProviderAccount},
	} {
		t.Run(strings.TrimSuffix(tc.provider+"-"+tc.guest, "-"), func(t *testing.T) {
			windows := tc.provider == config.ProviderAccount || tc.guest == config.GuestWindows
			if windows != (runtime.GOOS == "windows") {
				t.Skip("this place's hook runs on the other system")
			}
			p, err := providerFor(tc.provider)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			a := &AgentRun{Provider: tc.provider, Guest: tc.guest, Place: "mini-1", StateDir: dir, Self: program}
			l := p.launch(a)
			guard := l.Guard
			switch {
			case tc.provider == config.ProviderDocker:
				guard = strings.ReplaceAll(guard, dockerGuest+"/runner-up", program)
			case tc.provider == config.ProviderKVM:
				guard = strings.ReplaceAll(guard, kvmGuest+"/runner-up", program)
			case tc.provider == config.ProviderTart:
				// The clone's hook runs the runner-up beside it.
				if err := os.Symlink(program, filepath.Join(dir, "runner-up")); err != nil {
					t.Fatal(err)
				}
			case tc.guest == config.GuestWindows:
				// The guest program copies runner-up beside the hook.
				b, err := os.ReadFile(program)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, windowsGuestRunner), b, 0o755); err != nil {
					t.Fatal(err)
				}
			case tc.provider == config.ProviderContainer || tc.guest == config.GuestLinux:
				py := python(t)
				source, err := linuxGuest("x64", l)
				if err != nil {
					t.Fatal(err)
				}
				guest := filepath.Join(dir, "guest.py")
				if err := os.WriteFile(guest, []byte(source), 0o600); err != nil {
					t.Fatal(err)
				}
				guard = strings.NewReplacer("/usr/bin/python3", py+" -I", linuxGuestDir+"/guest.py", guest).Replace(guard)
			}
			hook := filepath.Join(dir, filepath.Base(strings.ReplaceAll(l.Hook, `\`, "/")))
			if err := os.WriteFile(hook, []byte(guard), 0o755); err != nil {
				t.Fatal(err)
			}
			run := func(file, name string) (string, bool) {
				var env []string
				for _, kv := range os.Environ() {
					if !strings.HasPrefix(kv, "GITHUB_EVENT_") {
						env = append(env, kv)
					}
				}
				path, err := filepath.Abs(event(file))
				if err != nil {
					t.Fatal(err)
				}
				return runAsRunner(t, hook, append(env, "GITHUB_EVENT_NAME="+name, "GITHUB_EVENT_PATH="+path))
			}
			if out, ran := run("pull-request-521-fork.json", "pull_request"); ran ||
				!strings.Contains(out, "runner-up refuses this job: pull request from a-contributor/tool.") {
				t.Errorf("a fork's job went on to its next step (%v) or the guard did not refuse it: %s", ran, out)
			}
			if out, ran := run("pull-request-527-same-repo.json", "pull_request"); !ran ||
				!strings.Contains(out, "runner-up: pull_request job from this repository; allowed") {
				t.Errorf("the repository's own job did not go on (%v): %s", ran, out)
			}
		})
	}
}

// A guard that cannot run refuses the job as one that says no does.
func TestHookWhoseGuardCannotRunRefusesTheJob(t *testing.T) {
	dir := t.TempDir()
	name, script := "fork-guard.sh", ForkGuardHook(filepath.Join(dir, "gone"))
	if runtime.GOOS == "windows" {
		name, script = guardFile, accountGuardScript(filepath.Join(dir, "gone.exe"))
	}
	hook := filepath.Join(dir, name)
	if err := os.WriteFile(hook, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, ran := runAsRunner(t, hook, os.Environ()); ran {
		t.Errorf("the job went on without its guard: %s", out)
	}
}
