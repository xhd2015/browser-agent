package local

import (
	"os"
	"path/filepath"
)

// OSEnvironment implements core.Environment with lazy OS calls.
type OSEnvironment struct {
	lookupEnv func(string) (string, bool)
	homeDir   func() (string, error)
	absPath   func(string) (string, error)
	args      func() []string
}

func (e *OSEnvironment) LookupEnv(key string) (string, bool) {
	if e.lookupEnv != nil {
		return e.lookupEnv(key)
	}
	return os.LookupEnv(key)
}

func (e *OSEnvironment) HomeDir() (string, error) {
	if e.homeDir != nil {
		return e.homeDir()
	}
	return os.UserHomeDir()
}

func (e *OSEnvironment) AbsPath(path string) (string, error) {
	if e.absPath != nil {
		return e.absPath(path)
	}
	return filepath.Abs(path)
}

func (e *OSEnvironment) Args() []string {
	if e.args != nil {
		return e.args()
	}
	return os.Args
}
