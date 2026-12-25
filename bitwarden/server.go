package bitwarden

import (
	"errors"
	"fmt"
	"net/http"
	"time"
)

const (
	defaultPort  = 8087
	startTimeout = 20 * time.Second
	pollInterval = 100 * time.Millisecond
	probeTimeout = 2 * time.Second
)

type serveSpec struct {
	dataDir string
	port    int
}

type launcher interface {
	name() string
	available() bool
	launch(spec serveSpec) error
	diagnose() string
}

type apiServer struct {
	spec      serveSpec
	launchers []launcher
	probe     func(url string) bool
	timeout   time.Duration
	interval  time.Duration
}

func newAPIServer(dataDir string) *apiServer {
	return &apiServer{
		spec:      serveSpec{dataDir: dataDir, port: defaultPort},
		launchers: []launcher{newSystemdLauncher(), newDetachedLauncher()},
		probe:     probeHTTP,
		timeout:   startTimeout,
		interval:  pollInterval,
	}
}

func (s apiServer) getURL() string {
	return fmt.Sprintf("http://localhost:%d", s.spec.port)
}

func (s apiServer) ensureRunning() error {
	if s.probe(s.getURL()) {
		return nil
	}

	var failures []error
	for _, l := range s.launchers {
		if !l.available() {
			continue
		}
		if err := l.launch(s.spec); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", l.name(), err))
			continue
		}
		if err := s.awaitReady(); err != nil {
			return fmt.Errorf("%s: %w: %s", l.name(), err, l.diagnose())
		}
		return nil
	}

	if len(failures) == 0 {
		return errors.New("no way to start the bitwarden api server: bw not found")
	}
	return fmt.Errorf("failed to start the bitwarden api server: %w", errors.Join(failures...))
}

func (s apiServer) awaitReady() error {
	deadline := time.Now().Add(s.timeout)
	for {
		if s.probe(s.getURL()) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("bitwarden api server not ready after %s", s.timeout)
		}
		time.Sleep(s.interval)
	}
}

func probeHTTP(url string) bool {
	client := http.Client{Timeout: probeTimeout}
	res, err := client.Get(url + fingerprintEndpoint)
	if err != nil {
		return false
	}
	_ = res.Body.Close()
	return true
}
