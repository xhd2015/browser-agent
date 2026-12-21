package client

import (
	"os"
	"strconv"
	"strings"
)

var valueFlagNames = map[string]bool{
	"--session-id":    true,
	"--base-dir":      true,
	"--host":          true,
	"--server-port":   true,
	"--addr":          true,
	"--browser":       true,
	"--tab-id":        true,
	"--tab-index":     true,
	"--timeout":       true,
	"--output":        true,
	"--output-dir":    true,
	"-o":              true,
	"--limit":         true,
	"--level":         true,
	"--url":           true,
	"--proxy-server":  true,
	"--root":          true,
	"--extension-dir": true,
}

func flagStringSet(args []string, name string) (string, bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == name {
			if i+1 < len(args) {
				return args[i+1], true
			}
			return "", true
		}
		if strings.HasPrefix(a, name+"=") {
			return strings.TrimPrefix(a, name+"="), true
		}
	}
	return "", false
}

func flagString(args []string, name string) string {
	v, _ := flagStringSet(args, name)
	return v
}

func flagBool(args []string, name string) bool {
	for _, a := range args {
		if a == name || a == name+"=true" {
			return true
		}
		if a == name+"=false" {
			return false
		}
	}
	return false
}

func flagPresent(args []string, name string) bool {
	_, ok := flagStringSet(args, name)
	return ok
}

func hasHelpFlag(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

func positionalArgs(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "" {
			continue
		}
		if a == "-o" || valueFlagNames[a] {
			i++
			continue
		}
		if strings.HasPrefix(a, "--") && strings.Contains(a, "=") {
			continue
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			continue
		}
		out = append(out, a)
	}
	return out
}

func takePositional(args []string, n int) string {
	pos := positionalArgs(args)
	if n < 0 || n >= len(pos) {
		return ""
	}
	return pos[n]
}

func argInt(args []string, name string) (int, bool, error) {
	raw, ok := flagStringSet(args, name)
	if !ok || strings.TrimSpace(raw) == "" {
		return 0, false, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, true, &flagValueError{name: name, value: raw}
	}
	return n, true, nil
}

type flagValueError struct {
	name, value string
}

func (e *flagValueError) Error() string {
	return "invalid " + e.name + " " + strconv.Quote(e.value)
}

func envLookup(env map[string]string, key string) (string, bool) {
	if env != nil {
		v, ok := env[key]
		return v, ok
	}
	return os.LookupEnv(key)
}
