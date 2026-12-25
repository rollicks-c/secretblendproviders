package bitwarden

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeLauncher struct {
	usable   bool
	err      error
	launched int
	onLaunch func()
}

func (f *fakeLauncher) name() string     { return "fake" }
func (f *fakeLauncher) available() bool  { return f.usable }
func (f *fakeLauncher) diagnose() string { return "fake diagnosis" }
func (f *fakeLauncher) launch(serveSpec) error {
	f.launched++
	if f.err == nil && f.onLaunch != nil {
		f.onLaunch()
	}
	return f.err
}

func testServer(up *bool, launchers ...launcher) apiServer {
	return apiServer{
		spec:      serveSpec{dataDir: "/data", port: 1234},
		launchers: launchers,
		probe:     func(string) bool { return *up },
		timeout:   50 * time.Millisecond,
		interval:  time.Millisecond,
	}
}

func TestEnsureRunning_ReusesRunningServer(t *testing.T) {
	up := true
	l := &fakeLauncher{usable: true}

	require.NoError(t, testServer(&up, l).ensureRunning())
	assert.Zero(t, l.launched)
}

func TestEnsureRunning_LaunchesWhenDown(t *testing.T) {
	up := false
	l := &fakeLauncher{usable: true, onLaunch: func() { up = true }}

	require.NoError(t, testServer(&up, l).ensureRunning())
	assert.Equal(t, 1, l.launched)
}

func TestEnsureRunning_FallsBackToNextLauncher(t *testing.T) {
	up := false
	skipped := &fakeLauncher{usable: false}
	broken := &fakeLauncher{usable: true, err: errors.New("no user bus")}
	working := &fakeLauncher{usable: true, onLaunch: func() { up = true }}

	require.NoError(t, testServer(&up, skipped, broken, working).ensureRunning())
	assert.Zero(t, skipped.launched)
	assert.Equal(t, 1, broken.launched)
	assert.Equal(t, 1, working.launched)
}

func TestEnsureRunning_NeverReadyReportsDiagnosis(t *testing.T) {
	up := false
	l := &fakeLauncher{usable: true}

	err := testServer(&up, l).ensureRunning()
	assert.ErrorContains(t, err, "not ready")
	assert.ErrorContains(t, err, "fake diagnosis")
}

func TestEnsureRunning_AllLaunchersFail(t *testing.T) {
	up := false
	l := &fakeLauncher{usable: true, err: errors.New("boom")}

	assert.ErrorContains(t, testServer(&up, l).ensureRunning(), "boom")
}

func TestEnsureRunning_NoLauncherAvailable(t *testing.T) {
	up := false
	assert.ErrorContains(t, testServer(&up, &fakeLauncher{}).ensureRunning(), "bw not found")
}

func TestGetURL(t *testing.T) {
	assert.Equal(t, "http://localhost:8087", newAPIServer("/data").getURL())
}

func TestProbeHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, fingerprintEndpoint, r.URL.Path)
	}))
	assert.True(t, probeHTTP(srv.URL))
	srv.Close()
	assert.False(t, probeHTTP(srv.URL))
}
