package bitwarden

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withPrompt(interactive bool, answers ...string) (Option, *int) {
	asked := 0
	return func(c *Client) {
		c.interactive = func() bool { return interactive }
		c.prompt = func() (string, error) {
			if asked >= len(answers) {
				return "", errors.New("no more answers")
			}
			asked++
			return answers[asked-1], nil
		}
	}, &asked
}

func TestInit_AlreadyUnlockedDoesNotPrompt(t *testing.T) {
	_, client := newFakeAPI(t, StatusUnlocked)
	opt, asked := withPrompt(true, "correct")
	opt(client)

	require.NoError(t, client.init())
	assert.Zero(t, *asked)
}

func TestInit_UnlocksWithPrompt(t *testing.T) {
	api, client := newFakeAPI(t, StatusLocked)
	opt, asked := withPrompt(true, "correct")
	opt(client)

	require.NoError(t, client.init())
	assert.Equal(t, 1, *asked)
	assert.Equal(t, StatusUnlocked, api.status)
}

func TestInit_RetriesWrongPassword(t *testing.T) {
	api, client := newFakeAPI(t, StatusLocked)
	opt, asked := withPrompt(true, "wrong", "correct")
	opt(client)

	require.NoError(t, client.init())
	assert.Equal(t, 2, *asked)
	assert.Equal(t, 2, api.unlocks)
}

func TestInit_GivesUpAfterMaxAttempts(t *testing.T) {
	api, client := newFakeAPI(t, StatusLocked)
	opt, asked := withPrompt(true, "a", "b", "c", "d")
	opt(client)

	assert.EqualError(t, client.init(), "Invalid master password.")
	assert.Equal(t, unlockAttempts, *asked)
	assert.Equal(t, StatusLocked, api.status)
}

func TestInit_PromptAborted(t *testing.T) {
	_, client := newFakeAPI(t, StatusLocked)
	opt, _ := withPrompt(true)
	opt(client)

	assert.EqualError(t, client.init(), "no more answers")
}

func TestInit_LockedWithoutTerminalFailsFast(t *testing.T) {
	api, client := newFakeAPI(t, StatusLocked)
	opt, asked := withPrompt(false, "correct")
	opt(client)

	assert.ErrorIs(t, client.init(), ErrLocked)
	assert.Zero(t, *asked)
	assert.Zero(t, api.unlocks)
}

func TestInit_Unauthenticated(t *testing.T) {
	_, client := newFakeAPI(t, StatusUnauthenticated)
	assert.ErrorIs(t, client.init(), ErrUnauthenticated)
}
