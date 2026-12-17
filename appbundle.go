// Copyright (c) 2026, the go-macos authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file.

// Package appbundle is the .app directory a macOS program lives in: whether
// the running process is inside one, and how to assemble one around an
// executable.
//
// A bare executable is not an application on this system. AppKit reads what a
// program is from the bundle around it, so a program that wants a menu-bar
// item, a dock tile, a name in the menu bar, notification permission or a
// place in Login Items has to be in one. Asked for from outside a bundle, a
// status item is asked for by nobody: it never appears, and the process ends
// without complaining.
//
// Everything here is path and file work — no AppKit, no cgo — so it builds and
// is tested on every platform, which is what makes a bundle assembler useful
// in a cross-compiling build.
package appbundle

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Bundle is a .app directory.
type Bundle struct {
	// Path is the .app directory itself.
	Path string
	// Name is what it is called, without the .app.
	Name string
}

// suffix is the layout every bundle has: the executable sits three levels
// down, and that shape is what identifies one from a path alone.
const suffix = ".app" + string(filepath.Separator) + "Contents" + string(filepath.Separator) + "MacOS"

// Of reports the bundle an executable path sits in, if it sits in one.
//
// It is a question about a path, not about the machine, so it answers the same
// way everywhere: a build on another platform can reason about a bundle it is
// assembling.
func Of(exePath string) (Bundle, bool) {
	dir := filepath.Dir(filepath.Clean(exePath))
	if !strings.HasSuffix(dir, suffix) {
		return Bundle{}, false
	}
	// Whatever carries the suffix has the segments above it, so there is
	// always something left to name: no guard here for an empty root.
	app := filepath.Dir(filepath.Dir(dir))
	return Bundle{Path: app, Name: strings.TrimSuffix(filepath.Base(app), ".app")}, true
}

// executable is a seam: the one call here that can fail for reasons of the
// machine rather than of the path.
var (
	executable = os.Executable
	mkdirAll   = os.MkdirAll
	writeFile  = os.WriteFile
)

// Running reports the bundle this process is in, if it is in one.
func Running() (Bundle, bool) {
	exe, err := executable()
	if err != nil {
		return Bundle{}, false
	}
	return Of(exe)
}

// Spec is what to assemble.
type Spec struct {
	// Dir is where the .app is written.
	Dir string
	// Name is the application's name, and the .app directory's.
	Name string
	// ExecutableName is the file name of the program inside Contents/MacOS, and
	// the CFBundleExecutable that names it. Empty means Name, which is what a
	// bundle has always done. It exists for a program whose Finder name is
	// capitalised but whose command line is not: "Notchd.app" running
	// "notchd".
	ExecutableName string
	// Identifier is the bundle identifier, in reverse-DNS form.
	Identifier string
	// Version is what the application reports as its version.
	Version string
	// Executable is the built program to put inside. It is copied, so the
	// caller keeps whatever it built.
	Executable string
	// Accessory asks for LSUIElement: a program with a menu-bar item and no
	// dock tile and no menu of its own, which is what a status-item
	// application is.
	Accessory bool
	// MinimumSystem is the oldest macOS this claims to run on. Empty leaves
	// the key out rather than inventing a floor.
	MinimumSystem string
	// UsageDescriptions are the NS...UsageDescription strings this program
	// needs, keyed by the plist key -- "NSCameraUsageDescription" and the like.
	//
	// ⛔ WITHOUT THE RIGHT ONE, macOS DOES NOT DENY THE PROGRAM, IT ENDS IT.
	// Touching a camera, a microphone, the Photos library or a dozen other
	// things from a program with no usage description for it is not a refusal a
	// caller can handle: TCC terminates the process with "This app has crashed
	// because it attempted to access privacy-sensitive data without a usage
	// description". A bare binary has no Info.plist at all, which is why a
	// program that needs any of these has to be a bundle.
	//
	// The value is shown to the person in the prompt, so it is a SENTENCE about
	// what this program wants it for -- "XR desk shows what the glasses see" --
	// and not the name of an API.
	UsageDescriptions map[string]string

	// Icon is a .icns file's bytes. Empty leaves the bundle without one,
	// which is an application drawn as a blank page everywhere it appears.
	//
	// It is bytes rather than a path because assembling a bundle is the last
	// step of a build, and by then the icon is as likely to be embedded in
	// the builder as sitting on disk beside it.
	Icon []byte
}

// Build assembles the bundle and reports where it put it.
//
// It replaces whatever was there: a bundle assembled over the top of an older
// one keeps files nothing refers to any more, and those are the ones that go
// stale without anybody noticing.
func Build(s Spec) (Bundle, error) {
	switch {
	case s.Name == "":
		return Bundle{}, errors.New("appbundle: an application with no name")
	case s.Identifier == "":
		return Bundle{}, errors.New("appbundle: an application with no identifier")
	case s.Executable == "":
		return Bundle{}, errors.New("appbundle: an application with nothing to run")
	case !plainName(s.Name):
		return Bundle{}, fmt.Errorf("appbundle: %q is not a file name", s.Name)
	case !plainName(s.exeName()):
		return Bundle{}, fmt.Errorf("appbundle: %q is not a file name", s.exeName())
	}
	exe, err := os.ReadFile(s.Executable)
	if err != nil {
		return Bundle{}, fmt.Errorf("appbundle: read %s: %w", s.Executable, err)
	}

	app := filepath.Join(s.Dir, s.Name+".app")
	if err := os.RemoveAll(app); err != nil {
		return Bundle{}, fmt.Errorf("appbundle: clear %s: %w", app, err)
	}
	macos := filepath.Join(app, "Contents", "MacOS")
	if err := mkdirAll(macos, 0o755); err != nil {
		return Bundle{}, fmt.Errorf("appbundle: create %s: %w", macos, err)
	}
	if err := writeFile(filepath.Join(macos, s.exeName()), exe, 0o755); err != nil {
		return Bundle{}, fmt.Errorf("appbundle: write the executable: %w", err)
	}
	if err := writeFile(filepath.Join(app, "Contents", "Info.plist"), []byte(s.plist()), 0o644); err != nil {
		return Bundle{}, fmt.Errorf("appbundle: write Info.plist: %w", err)
	}
	// Eight bytes the Finder has read since long before Info.plist existed.
	// Nothing fails without it and everything is very slightly wrong: it is
	// the sort of omission that surfaces years later as an application that
	// will not associate with its own documents.
	if err := writeFile(filepath.Join(app, "Contents", "PkgInfo"), []byte("APPL????"), 0o644); err != nil {
		return Bundle{}, fmt.Errorf("appbundle: write PkgInfo: %w", err)
	}
	if len(s.Icon) > 0 {
		res := filepath.Join(app, "Contents", "Resources")
		if err := mkdirAll(res, 0o755); err != nil {
			return Bundle{}, fmt.Errorf("appbundle: create %s: %w", res, err)
		}
		if err := writeFile(filepath.Join(res, s.Name+".icns"), s.Icon, 0o644); err != nil {
			return Bundle{}, fmt.Errorf("appbundle: write the icon: %w", err)
		}
	}
	return Bundle{Path: app, Name: s.Name}, nil
}

// plainName reports whether n names one file: no separator, not "." or "..".
// A name that fails it would put the bundle, or the program, outside the
// directory it was asked for.
func plainName(n string) bool {
	return n != "." && n != ".." && filepath.Base(n) == n
}

// exeName is the file under Contents/MacOS.
func (s Spec) exeName() string {
	if s.ExecutableName == "" {
		return s.Name
	}
	return s.ExecutableName
}

// plist is what the application claims to be.
func (s Spec) plist() string {
	version := s.Version
	if version == "" {
		version = "0.0.0"
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString("<plist version=\"1.0\">\n<dict>\n")
	// ⛔ ESCAPED. A plist is XML, and an application called "Bed & Breakfast"
	// or a usage description with an apostrophe in it would otherwise produce a
	// file macOS cannot parse -- which does not fail loudly either: a bundle
	// with an unreadable Info.plist is a bundle the Finder refuses to open, with
	// no message that names the reason.
	pair := func(k, v string) {
		fmt.Fprintf(&b, "\t<key>%s</key>\n\t<string>%s</string>\n", plistEscape(k), plistEscape(v))
	}
	pair("CFBundleName", s.Name)
	pair("CFBundleDisplayName", s.Name)
	pair("CFBundleExecutable", s.exeName())
	pair("CFBundleIdentifier", s.Identifier)
	pair("CFBundlePackageType", "APPL")
	pair("CFBundleInfoDictionaryVersion", "6.0")
	pair("CFBundleShortVersionString", version)
	pair("CFBundleVersion", version)
	if s.MinimumSystem != "" {
		pair("LSMinimumSystemVersion", s.MinimumSystem)
	}
	if len(s.Icon) > 0 {
		pair("CFBundleIconFile", s.Name)
	}
	if s.Accessory {
		b.WriteString("\t<key>LSUIElement</key>\n\t<true/>\n")
	}
	// In a stable order, so the same Spec always produces the same file: a
	// bundle whose plist changes between builds for no reason is a bundle that
	// looks modified to everything that watches it.
	for _, k := range slices.Sorted(maps.Keys(s.UsageDescriptions)) {
		pair(k, s.UsageDescriptions[k])
	}
	b.WriteString("\t<key>NSHighResolutionCapable</key>\n\t<true/>\n")
	b.WriteString("</dict>\n</plist>\n")
	return b.String()
}

// plistEscape makes a string safe to put between XML tags.
//
// The five predefined entities, and no more: a plist is read by CFPropertyList
// rather than by a general parser, and inventing numeric escapes for anything
// else would produce a file that is valid XML and not the string that was
// meant.
func plistEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&apos;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
