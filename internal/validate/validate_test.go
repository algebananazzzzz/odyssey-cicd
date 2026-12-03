package validate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/algebananazzzzz/odyssey/internal/types"
)

// fragmentsCopy gives a test its own writable fragments tree to break.
func fragmentsCopy(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "fragments")
	if err := os.CopyFS(root, os.DirFS("../../fragments")); err != nil {
		t.Fatal(err)
	}
	return root
}

func realManifest(t *testing.T) *types.Manifest {
	t.Helper()
	m, err := Manifest(os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestReferencesMissingModule(t *testing.T) {
	root := fragmentsCopy(t)
	m := realManifest(t)
	spec := m.Architectures["aws-ecs"]
	spec.Modules = []string{"nope"}
	m.Architectures["aws-ecs"] = spec
	err := references(root, m)
	if err == nil || !strings.Contains(err.Error(), `module "nope"`) {
		t.Fatalf("want missing module error, got %v", err)
	}
}
