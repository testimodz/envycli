package scenario

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAndValidate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s.yaml")
	content := `name: smoke
steps:
  - action: install
    path: app.apk
  - action: clear
    package: com.example.app
  - action: wait
    seconds: 1
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if sc.Name != "smoke" || len(sc.Steps) != 3 {
		t.Fatalf("unexpected scenario: %+v", sc)
	}
	if sc.Steps[0].Path != filepath.Join(dir, "app.apk") {
		t.Errorf("relative path not resolved: %q", sc.Steps[0].Path)
	}

	bad := filepath.Join(dir, "bad.yaml")
	_ = os.WriteFile(bad, []byte("steps:\n  - action: clear\n"), 0o644)
	if _, err := Load(bad); err == nil {
		t.Error("expected validation error for missing package")
	}
	_ = os.WriteFile(bad, []byte("steps:\n  - action: nope\n"), 0o644)
	if _, err := Load(bad); err == nil {
		t.Error("expected error for unknown action")
	}
}
