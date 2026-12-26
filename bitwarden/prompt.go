package bitwarden

import (
	"errors"
	"io"
	"unicode/utf8"
)

const (
	keyInterrupt = 0x03
	keyEOF       = 0x04
	keyBackspace = 0x08
	keyDelete    = 0x7f
)

var ErrPromptAborted = errors.New("password prompt aborted")

func readSecret(input io.Reader) (string, error) {
	var secret []byte
	key := make([]byte, 1)
	for {
		if _, err := input.Read(key); err != nil {
			if errors.Is(err, io.EOF) {
				return "", ErrPromptAborted
			}
			return "", err
		}
		switch key[0] {
		case '\r', '\n':
			return string(secret), nil
		case keyInterrupt, keyEOF:
			return "", ErrPromptAborted
		case keyBackspace, keyDelete:
			_, size := utf8.DecodeLastRune(secret)
			secret = secret[:len(secret)-size]
		default:
			secret = append(secret, key[0])
		}
	}
}
