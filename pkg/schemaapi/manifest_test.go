package schemaapi

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadManifest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "providers.manifest.json")
	if err := os.WriteFile(path, []byte(`{
  "prefix": "test",
  "providers": [
    {"source": "hashicorp/random", "version": "3.6.2"}
  ]
}`), 0o644); err != nil {
		t.Fatal(err)
	}

	manifest, err := LoadManifest(path)
	if err != nil {
		t.Fatalf("LoadManifest() error = %v", err)
	}
	if manifest.Prefix != "test" {
		t.Fatalf("prefix = %q", manifest.Prefix)
	}
	if len(manifest.Providers) != 1 {
		t.Fatalf("providers length = %d", len(manifest.Providers))
	}
}
