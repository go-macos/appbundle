// Copyright (c) 2026, the go-macos authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file.

package appbundle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExecutableNameIsIndependentOfTheBundleName covers a bundle whose Finder
// name is capitalised and whose command is not: the file under Contents/MacOS
// and CFBundleExecutable both follow ExecutableName, the directory and the
// icon follow Name, and an empty ExecutableName keeps the old behaviour.
func TestExecutableNameIsIndependentOfTheBundleName(t *testing.T) {
	src := filepath.Join(t.TempDir(), "built")
	if err := os.WriteFile(src, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ exeName, want string }{
		{"notchd", "notchd"},
		{"", "Notchd"},
	} {
		dir := t.TempDir()
		b, err := Build(Spec{
			Dir: dir, Name: "Notchd", ExecutableName: tc.exeName,
			Identifier: "io.example.notchd", Executable: src, Icon: []byte("icns"),
		})
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Base(b.Path) != "Notchd.app" {
			t.Errorf("bundle directory = %q", b.Path)
		}
		if _, err := os.Stat(filepath.Join(b.Path, "Contents", "MacOS", tc.want)); err != nil {
			t.Errorf("ExecutableName %q: no %s under Contents/MacOS: %v", tc.exeName, tc.want, err)
		}
		if _, err := os.Stat(filepath.Join(b.Path, "Contents", "Resources", "Notchd.icns")); err != nil {
			t.Errorf("icon follows Name: %v", err)
		}
		plist, err := os.ReadFile(filepath.Join(b.Path, "Contents", "Info.plist"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(plist), "<key>CFBundleExecutable</key>\n\t<string>"+tc.want+"</string>") {
			t.Errorf("ExecutableName %q: CFBundleExecutable is not %q:\n%s", tc.exeName, tc.want, plist)
		}
		if !strings.Contains(string(plist), "<key>CFBundleName</key>\n\t<string>Notchd</string>") {
			t.Errorf("CFBundleName must stay the Finder name:\n%s", plist)
		}
	}
}
