package bitwarden

import (
	"errors"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadSecret(t *testing.T) {
	cases := []struct{ name, input, want string }{
		{"carriage return ends input", "dummy\rignored", "dummy"},
		{"newline ends input", "dummy\n", "dummy"},
		{"empty", "\r", ""},
		{"backspace removes last char", "dux\x7fmmy\x08y\r", "dummy"},
		{"backspace on empty input", "\x7f\x7fok\r", "ok"},
		{"backspace removes a whole rune", "p\u00e4x\x7f\x7f\u00f6\r", "p\u00f6"},
		{"spaces and symbols are kept", " a b$\\!\r", " a b$\\!"},
	}
	for _, tc := range cases {
		got, err := readSecret(strings.NewReader(tc.input))
		require.NoError(t, err, tc.name)
		assert.Equal(t, tc.want, got, tc.name)
	}
}

func TestReadSecret_Aborted(t *testing.T) {
	for _, input := range []string{"abc\x03", "abc\x04", "abc", ""} {
		_, err := readSecret(strings.NewReader(input))
		assert.ErrorIs(t, err, ErrPromptAborted, "%q", input)
	}
}

func TestReadSecret_ReadError(t *testing.T) {
	broken := errors.New("tty gone")
	_, err := readSecret(iotest.ErrReader(broken))
	assert.ErrorIs(t, err, broken)
}
