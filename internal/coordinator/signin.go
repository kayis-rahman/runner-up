package coordinator

import (
	"os"
	"strings"
)

// A job on the coordinator's own machine may run as the coordinator's user,
// so a token the coordinator was started with in its environment, as a
// service hands it over, is taken out of that environment before the
// coordinator starts anything. Only the token program and the coordinator's
// own restart are given it back.
var heldSignIn []string

// signInVars are the variables the GitHub command line reads a github.com
// token from, the one it prefers first.
var signInVars = []string{"GH_TOKEN", "GITHUB_TOKEN"}

// keepSignInPrivate holds the sign-in variables and closes the process to
// others of its user. Serve calls it before it starts anything, which would
// inherit the environment.
func keepSignInPrivate() error {
	for _, name := range signInVars {
		if v, ok := os.LookupEnv(name); ok {
			heldSignIn = append(heldSignIn, name+"="+v)
			os.Unsetenv(name)
		}
	}
	// Unsetting leaves the variables in /proc/PID/environ, and the token is in
	// memory either way.
	return hideProcess()
}

// heldToken is the first held token, or "".
func heldToken() string {
	for _, kv := range heldSignIn {
		if _, v, _ := strings.Cut(kv, "="); v != "" {
			return v
		}
	}
	return ""
}
