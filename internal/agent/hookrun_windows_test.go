package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kunchenguid/runner-up/internal/testrun"
)

// runAsRunner runs the job-started hook at hook as GitHub's runner does (its
// ScriptHandler.cs, 2.338.1, dot-sourcing a .ps1 hook): the job process starts
// it, and runs its next step whatever the hook ends with, as it does for a step
// marked always(). It returns what the job printed and whether that step ran.
func runAsRunner(t testing.TB, hook string, env []string) (string, bool) {
	t.Helper()
	powershell, _ := windowsPowerShell(t)
	worker := filepath.Join(t.TempDir(), "worker.ps1")
	script := "& " + psQuote(powershell) + " -NoProfile -NonInteractive -ExecutionPolicy Bypass -command \". " +
		psQuote(hook) + "\"\n'the next step ran'\n"
	if err := os.WriteFile(worker, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := testrun.Command(t, powershell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", worker)
	cmd.Env = env
	out, _ := cmd.CombinedOutput()
	return string(out), strings.Contains(string(out), "the next step ran")
}
