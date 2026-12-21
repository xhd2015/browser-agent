package local

import "strings"

// BuildChromeArgs returns default-profile Chrome launch args.
func BuildChromeArgs(sessionURL, extensionPath string) []string {
	_ = extensionPath
	args := []string{"--new-window"}
	if strings.TrimSpace(sessionURL) != "" {
		args = append(args, sessionURL)
	}
	return args
}

// BuildManagedChromeArgs returns isolated-profile Chrome launch args.
func BuildManagedChromeArgs(dataDir, extensionPath, url string) []string {
	args := []string{
		"--user-data-dir=" + dataDir,
		"--load-extension=" + extensionPath,
		"--new-window",
	}
	if strings.TrimSpace(url) != "" {
		args = append(args, url)
	}
	return args
}

// BuildFirefoxOpenArgs returns Firefox launch args for a session URL.
func BuildFirefoxOpenArgs(sessionURL string) []string {
	args := []string{"-new-window"}
	if strings.TrimSpace(sessionURL) != "" {
		args = append(args, sessionURL)
	}
	return args
}
