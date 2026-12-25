package bitwarden

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/rollicks-c/configcove"
)

const (
	dataDirEnv  = "BITWARDENCLI_APPDATA_DIR"
	logFileName = "bw-serve.log"
	logTailSize = 500
)

type detachedLauncher struct {
	logPath  string
	lookPath func(file string) (string, error)
}

func newDetachedLauncher() detachedLauncher {
	return detachedLauncher{
		logPath:  filepath.Join(configcove.ConfigDir(appName), logFileName),
		lookPath: exec.LookPath,
	}
}

func (l detachedLauncher) name() string {
	return "detached process"
}

func (l detachedLauncher) available() bool {
	_, err := l.lookPath("bw")
	return err == nil
}

func (l detachedLauncher) launch(spec serveSpec) error {
	bw, err := l.lookPath("bw")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(l.logPath), 0o700); err != nil {
		return err
	}
	logFile, err := os.OpenFile(l.logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()

	cmd := exec.Command(bw, "serve", "--port", fmt.Sprint(spec.port))
	cmd.Env = append(os.Environ(), dataDirEnv+"="+spec.dataDir)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func (l detachedLauncher) diagnose() string {
	raw, err := os.ReadFile(l.logPath)
	if err != nil {
		return "no log available"
	}
	out := strings.TrimSpace(string(raw))
	if len(out) > logTailSize {
		out = out[len(out)-logTailSize:]
	}
	return out
}
