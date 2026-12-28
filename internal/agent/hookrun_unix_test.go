//go:build !windows

package agent

import (
	"strings"
	"testing"

	"github.com/kunchenguid/runner-up/internal/testrun"
)

// runAsRunner runs the job-started hook at hook as GitHub's runner does (its
// StepsRunner.cs and ScriptHandler.cs, 2.338.1): the job process starts it
// with bash -e, and runs its next step whatever the hook ends with, as it does
// for a step marked always(). It returns what the job printed and whether that
// step ran.
func runAsRunner(t *testing.T, hook string, env []string) (string, bool) {
	t.Helper()
	cmd := testrun.Command(t, "bash", "-c", "bash -e \"$1\"\necho the next step ran", "worker", hook)
	cmd.Env = env
	out, _ := cmd.CombinedOutput()
	return string(out), strings.Contains(string(out), "the next step ran\n")
}
