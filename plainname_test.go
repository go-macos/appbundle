package appbundle

import (
	"os"
	"path/filepath"
	"testing"
)

// TestNamesThatAreNotFileNamesAreRefused keeps both names inside the directory:
// "../../x" would write the program, or the bundle, somewhere else.
func TestNamesThatAreNotFileNamesAreRefused(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{".", "..", "../../x", "a/b", "/abs"} {
		dir := t.TempDir()
		for _, s := range []Spec{
			{Dir: dir, Name: "App", ExecutableName: bad, Identifier: "io.example.a", Executable: exe},
			{Dir: dir, Name: bad, Identifier: "io.example.a", Executable: exe},
		} {
			if _, err := Build(s); err == nil {
				t.Errorf("Build accepted the name %q (Name %q, ExecutableName %q)", bad, s.Name, s.ExecutableName)
			}
		}
	}
}
