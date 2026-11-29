package main

// Login-shell PATH injection.
//
// A macOS GUI app launched by Finder/launchd inherits a bare PATH
// (/usr/bin:/bin:/usr/sbin:/sbin) — it does NOT source the user's shell
// profile. The R2 upload's `wrangler` (or `npx`) typically lives in Homebrew,
// an npm global dir, mise, etc. Without help it is invisible and every upload
// fails as "not installed". So at startup we ask a login shell what PATH it
// computes and adopt it. (The AI Assist needs no CLI on PATH: it talks to the
// llm-gateway socket.)
//
// The shell exec is a stubbable var, so this is unit tested without depending
// on the host's real shell.

import (
	"os"
	"os/exec"
	"strings"
)

// runShellPath asks the given shell, run as a login shell, to print the PATH
// it ends up with. Overridable in tests.
var runShellPath = func(shell string) (string, error) {
	// -l: login shell (sources .zprofile/.bash_profile etc.); -c: run and exit.
	out, err := exec.Command(shell, "-lc", `printf %s "$PATH"`).Output()
	return string(out), err
}

// loginShellPath returns the PATH a login shell computes, or "" if it can't be
// determined.
func loginShellPath() string {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh" // macOS default since Catalina
	}
	out, err := runShellPath(shell)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// injectLoginPath replaces the process PATH with the login shell's, so
// exec.LookPath (and thus wrangler) resolves the same binaries the user's
// terminal does. A no-op when the lookup fails, leaving PATH untouched.
func injectLoginPath() {
	if p := loginShellPath(); p != "" {
		_ = os.Setenv("PATH", p)
	}
}
