package bitwarden

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordedRun struct {
	calls   []string
	active  []bool
	runErr  error
	journal string
}

func (r *recordedRun) run(name string, args ...string) (string, error) {
	call := name + " " + strings.Join(args, " ")
	r.calls = append(r.calls, call)
	switch {
	case strings.Contains(call, "is-active"):
		active := r.active[0]
		if len(r.active) > 1 {
			r.active = r.active[1:]
		}
		if !active {
			return "", errors.New("inactive")
		}
		return "", nil
	case name == "systemd-run":
		return "run output", r.runErr
	case name == "journalctl":
		if r.journal == "" {
			return "", errors.New("no journal")
		}
		return r.journal, nil
	}
	return "", nil
}

func (r *recordedRun) called(prefix string) (string, bool) {
	for _, c := range r.calls {
		if strings.HasPrefix(c, prefix) {
			return c, true
		}
	}
	return "", false
}

func found(file string) (string, error)   { return "/usr/bin/" + file, nil }
func missing(file string) (string, error) { return "", errors.New(file + " not found") }

func TestSystemdLauncher_Available(t *testing.T) {
	assert.True(t, systemdLauncher{lookPath: found}.available())
	assert.False(t, systemdLauncher{lookPath: missing}.available())
}

func TestSystemdLauncher_StartsTransientUnit(t *testing.T) {
	rec := &recordedRun{active: []bool{false}}
	l := systemdLauncher{run: rec.run, lookPath: found}

	require.NoError(t, l.launch(serveSpec{dataDir: "/data dir", port: 8087}))

	_, reset := rec.called("systemctl --user reset-failed " + systemdUnit)
	assert.True(t, reset)
	call, ok := rec.called("systemd-run")
	require.True(t, ok)
	assert.Contains(t, call, "--user")
	assert.Contains(t, call, "--unit="+systemdUnit)
	assert.Contains(t, call, "--property=Restart=on-failure")
	assert.Contains(t, call, "--setenv=BITWARDENCLI_APPDATA_DIR=/data dir")
	assert.True(t, strings.HasSuffix(call, "/usr/bin/bw serve --port 8087"), call)
}

func TestSystemdLauncher_ActiveUnitIsNotStartedAgain(t *testing.T) {
	rec := &recordedRun{active: []bool{true}}
	l := systemdLauncher{run: rec.run, lookPath: found}

	require.NoError(t, l.launch(serveSpec{}))
	_, started := rec.called("systemd-run")
	assert.False(t, started)
}

func TestSystemdLauncher_StartFails(t *testing.T) {
	rec := &recordedRun{active: []bool{false}, runErr: errors.New("exit status 1")}
	l := systemdLauncher{run: rec.run, lookPath: found}

	err := l.launch(serveSpec{})
	assert.ErrorContains(t, err, "exit status 1")
	assert.ErrorContains(t, err, "run output")
}

func TestSystemdLauncher_LostStartRaceIsFine(t *testing.T) {
	rec := &recordedRun{active: []bool{false, true}, runErr: errors.New("unit already exists")}
	l := systemdLauncher{run: rec.run, lookPath: found}

	assert.NoError(t, l.launch(serveSpec{}))
}

func TestSystemdLauncher_BwMissing(t *testing.T) {
	rec := &recordedRun{active: []bool{false}}
	l := systemdLauncher{run: rec.run, lookPath: missing}

	assert.ErrorContains(t, l.launch(serveSpec{}), "bw not found")
}

func TestSystemdLauncher_Diagnose(t *testing.T) {
	rec := &recordedRun{journal: "You are not logged in.\n"}
	l := systemdLauncher{run: rec.run}
	assert.Equal(t, "You are not logged in.", l.diagnose())

	assert.Equal(t, "no journal available", systemdLauncher{run: (&recordedRun{}).run}.diagnose())
}

func TestRunCommand(t *testing.T) {
	out, err := runCommand("sh", "-c", "echo out; echo err >&2")
	require.NoError(t, err)
	assert.Equal(t, "out\nerr\n", out)

	_, err = runCommand("sh", "-c", "exit 3")
	assert.Error(t, err)
}

func fakeBw(t *testing.T, script string) func(string) (string, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bw")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755))
	return func(string) (string, error) { return path, nil }
}

func TestDetachedLauncher_RunsBwInOwnSession(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "invocation")
	script := `echo "$@ dir=$BITWARDENCLI_APPDATA_DIR sid=$(ps -o sid= -p $$ | tr -d ' ') pid=$$" > ` + out + `; echo started`
	l := detachedLauncher{logPath: filepath.Join(dir, "logs", "bw-serve.log"), lookPath: fakeBw(t, script)}

	require.NoError(t, l.launch(serveSpec{dataDir: "/data", port: 4321}))

	var raw []byte
	require.Eventually(t, func() bool {
		raw, _ = os.ReadFile(out)
		return strings.Contains(string(raw), "pid=")
	}, 5*time.Second, 10*time.Millisecond)
	fields := strings.Fields(string(raw))
	assert.Equal(t, []string{"serve", "--port", "4321", "dir=/data"}, fields[:4])
	assert.Equal(t, strings.TrimPrefix(fields[5], "pid="), strings.TrimPrefix(fields[4], "sid="))

	require.Eventually(t, func() bool { return l.diagnose() == "started" }, 5*time.Second, 10*time.Millisecond)
}

func TestDetachedLauncher_Available(t *testing.T) {
	assert.True(t, detachedLauncher{lookPath: found}.available())
	assert.False(t, detachedLauncher{lookPath: missing}.available())
}

func TestDetachedLauncher_BwMissing(t *testing.T) {
	l := detachedLauncher{logPath: filepath.Join(t.TempDir(), "log"), lookPath: missing}
	assert.ErrorContains(t, l.launch(serveSpec{}), "bw not found")
}

func TestDetachedLauncher_DiagnoseTruncatesAndHandlesMissingLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	l := detachedLauncher{logPath: path}
	assert.Equal(t, "no log available", l.diagnose())

	require.NoError(t, os.WriteFile(path, []byte(strings.Repeat("x", logTailSize)+"END"), 0o600))
	got := l.diagnose()
	assert.Len(t, got, logTailSize)
	assert.True(t, strings.HasSuffix(got, "END"))
}

func TestNewLaunchers(t *testing.T) {
	assert.Equal(t, "systemd user service "+systemdUnit, newSystemdLauncher().name())
	d := newDetachedLauncher()
	assert.Equal(t, "detached process", d.name())
	assert.Equal(t, logFileName, filepath.Base(d.logPath))
}

func TestNewClient_UsesRunningServer(t *testing.T) {
	ln, err := net.Listen("tcp", "localhost:8087")
	if err != nil {
		t.Skip("port 8087 in use, cannot fake the api server")
	}
	api := &fakeAPI{status: StatusUnlocked}
	srv := newUnstartedServer(ln, api)
	defer srv.Close()

	client, err := NewClient(t.TempDir())
	require.NoError(t, err)
	item, err := client.GetItem("id-1")
	require.NoError(t, err)
	assert.Equal(t, "fixture", item.Name)
}
