package local

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

// CryptoIDSource implements core.IDSource using crypto/rand on explicit calls.
type CryptoIDSource struct {
	Reader io.Reader
}

func (s *CryptoIDSource) reader() io.Reader {
	if s.Reader != nil {
		return s.Reader
	}
	return rand.Reader
}

func (s *CryptoIDSource) readBytes(n int) ([]byte, error) {
	if n <= 0 {
		return nil, fmt.Errorf("id source: invalid byte count %d", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(s.reader(), buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func (s *CryptoIDSource) NewSessionID() (string, error) {
	buf, err := s.readBytes(6)
	if err != nil {
		return "", err
	}
	return core.SessionIDFromBytes(buf), nil
}

func (s *CryptoIDSource) NewID(prefix string) (string, error) {
	buf, err := s.readBytes(8)
	if err != nil {
		return "", err
	}
	return prefix + "-" + hex.EncodeToString(buf), nil
}

func (s *CryptoIDSource) NewToken(nbytes int) (string, error) {
	buf, err := s.readBytes(nbytes)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
