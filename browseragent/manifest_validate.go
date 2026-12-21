package browseragent

import (
	"fmt"
	"os"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

// ValidateExtensionManifestJSON checks that manifest JSON bytes satisfy the
// production permission contract.
func ValidateExtensionManifestJSON(data []byte) error {
	return core.ValidateExtensionManifestJSON(data)
}

// ValidateExtensionManifestPath reads path and validates with
// ValidateExtensionManifestJSON.
func ValidateExtensionManifestPath(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("extension manifest: read %s: %w", path, err)
	}
	return ValidateExtensionManifestJSON(data)
}
