package bitwarden

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	xterm "golang.org/x/term"
)

const (
	appName             = "sb.bitwarden"
	fingerprintEndpoint = "/object/fingerprint/me"
	requestTimeout      = 60 * time.Second
	unlockAttempts      = 3
)

var (
	ErrLocked          = errors.New("bitwarden vault is locked")
	ErrUnauthenticated = errors.New("bitwarden is not logged in, run: bw login")
)

type Client struct {
	baseURL     string
	http        *http.Client
	prompt      func() (string, error)
	interactive func() bool
}

type Option func(c *Client)

func newClient(baseURL string, options ...Option) *Client {
	client := &Client{
		baseURL:     baseURL,
		http:        &http.Client{Timeout: requestTimeout},
		prompt:      promptPassword,
		interactive: stdinIsTerminal,
	}
	for _, opt := range options {
		opt(client)
	}
	return client
}

func (c Client) init() error {
	locked, err := c.IsLocked()
	if err != nil {
		return err
	}
	if !locked {
		return nil
	}
	if !c.interactive() {
		return fmt.Errorf("%w: run it once in a terminal to unlock", ErrLocked)
	}
	return c.unlockInteractively()
}

func (c Client) unlockInteractively() error {
	var lastErr error
	for range unlockAttempts {
		password, err := c.prompt()
		if err != nil {
			return err
		}
		if lastErr = c.Unlock(password); lastErr == nil {
			return nil
		}
		_, _ = fmt.Fprintln(os.Stderr, lastErr.Error())
	}
	return lastErr
}

func promptPassword() (string, error) {
	_, _ = fmt.Fprint(os.Stderr, "enter bitwarden password: ")
	raw, err := xterm.ReadPassword(int(os.Stdin.Fd()))
	_, _ = fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func stdinIsTerminal() bool {
	return xterm.IsTerminal(int(os.Stdin.Fd()))
}
