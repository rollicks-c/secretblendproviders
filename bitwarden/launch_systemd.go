package bitwarden

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const systemdUnit = "sb-bitwarden-serve"

type commandRunner func(name string, args ...string) (string, error)

type systemdLauncher struct {
	run      commandRunner
	lookPath func(file string) (string, error)
}

func newSystemdLauncher() systemdLauncher {
	return systemdLauncher{run: runCommand, lookPath: exec.LookPath}
}

func (l systemdLauncher) name() string {
	return "systemd user service " + systemdUnit
}

func (l systemdLauncher) available() bool {
	for _, bin := range []string{"systemd-run", "systemctl", "bw"} {
		if _, err := l.lookPath(bin); err != nil {
			return false
		}
	}
	return true
}

func (l systemdLauncher) launch(spec serveSpec) error {
	if l.isActive() {
		return nil
	}
	bw, err := l.lookPath("bw")
	if err != nil {
		return err
	}

	_, _ = l.run("systemctl", "--user", "reset-failed", systemdUnit)
	out, err := l.run("systemd-run", l.runArgs(bw, spec)...)
	if err != nil && !l.isActive() {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(out))
	}
	return nil
}

func (l systemdLauncher) runArgs(bw string, spec serveSpec) []string {
	return []string{
		"--user", "--quiet", "--collect",
		"--unit=" + systemdUnit,
		"--description=Bitwarden API server for secretblend",
		"--property=Restart=on-failure",
		"--property=RestartSec=2",
		"--setenv=" + dataDirEnv + "=" + spec.dataDir,
		"--setenv=PATH=" + os.Getenv("PATH"),
		bw, "serve", "--port", fmt.Sprint(spec.port),
	}
}

func (l systemdLauncher) isActive() bool {
	_, err := l.run("systemctl", "--user", "is-active", "--quiet", systemdUnit)
	return err == nil
}

func (l systemdLauncher) diagnose() string {
	out, err := l.run("journalctl", "--user", "--unit", systemdUnit, "--lines", "5", "--no-pager", "--output", "cat")
	if err != nil {
		return "no journal available"
	}
	return strings.TrimSpace(out)
}

func runCommand(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	return string(out), err
}
