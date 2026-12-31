//go:build !windows

package cmd

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/actions/scaleset"
)

// Intent (the owner's ask: keep the coordinator's GitHub token out of every
// job): a coordinator whose service hands it the token in its environment
// still signs in with it, but nothing it starts on its own machine, where a
// job runs as its user, is handed it, and on Linux its user cannot read it
// from the coordinator's process.
func TestTokenFromTheServiceStaysInTheCoordinator(t *testing.T) {
	e := newE2E(t)
	signIns := filepath.Join(e.dir, "sign-ins")
	e.env = append(e.env, "GH_TOKEN=github_pat_11AAAA", "GITHUB_TOKEN=github_pat_11BBBB", signInsEnv+"="+signIns)
	// The machine is the coordinator's own, so no SSH stands between them.
	e.cfg.Machines[0].SSH = nil
	os.WriteFile(filepath.Join(e.dir, "bin", "docker"), []byte(strings.Replace(fakeDocker,
		"d=$E2E_DIR/docker\n", "d=$E2E_DIR/docker\nenv >> \"$d/env\"\n", 1)), 0o755)
	e.save()
	e.actions.send(scaleset.JobAvailable{JobMessageBase: jobMessage(verifyJob(t), scaleset.MessageTypeJobAvailable)})
	e.serve()
	e.eventually("a container starts for the job", func() bool { pid, _ := e.container(); return pid > 0 })

	env := e.lines(filepath.Join(e.dir, "docker", "env"))
	if !slices.Contains(env, "E2E_DIR="+e.dir) {
		t.Fatalf("docker's environment was not recorded: %q", env)
	}
	for _, kv := range env {
		if strings.Contains(kv, "github_pat_") {
			name, _, _ := strings.Cut(kv, "=")
			t.Errorf("a program the coordinator's machine ran was handed the token in %s", name)
		}
	}
	if got := e.lines(signIns); len(got) == 0 || !strings.HasSuffix(got[0], " github_pat_11AAAA") {
		t.Errorf("the coordinator signed in with %q, want the GH_TOKEN it was started with", got)
	}
	if runtime.GOOS == "linux" && os.Geteuid() != 0 {
		_, err := os.ReadFile("/proc/" + strconv.Itoa(e.serving.Process.Pid) + "/environ")
		if !errors.Is(err, fs.ErrPermission) {
			t.Errorf("reading the coordinator's environment as its own user: %v, want permission denied", err)
		}
	}
	pid, _ := e.container()
	e.startJob(pid)
	e.endJob(pid)
}
