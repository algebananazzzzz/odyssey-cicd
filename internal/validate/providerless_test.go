package validate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/algebananazzzzz/odyssey/internal/types"
)

func TestReferencesProviderless(t *testing.T) {
	root := fragmentsCopy(t)
	if err := os.MkdirAll(filepath.Join(root, "makefile/deploy/git-only"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := realManifest(t)
	m.Architectures["git-only"] = types.Spec{}
	if err := references(root, m); err != nil {
		t.Fatalf("providerless architecture rejected: %v", err)
	}
}
