package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/kehsiaocuba-ux/imon/internal/help"
	"github.com/kehsiaocuba-ux/imon/internal/icon"
)

// infoPlist describes imon.app to macOS: a menu bar app (LSUIElement: no
// Dock icon, no menu of its own) for macOS 12 or newer.
func infoPlist(ver string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key>
	<string>imon</string>
	<key>CFBundleDisplayName</key>
	<string>imon</string>
	<key>CFBundleIdentifier</key>
	<string>` + bundleID + `</string>
	<key>CFBundleVersion</key>
	<string>` + ver + `</string>
	<key>CFBundleShortVersionString</key>
	<string>` + ver + `</string>
	<key>CFBundleExecutable</key>
	<string>imon</string>
	<key>CFBundleIconFile</key>
	<string>imon</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>LSMinimumSystemVersion</key>
	<string>12.0</string>
	<key>LSUIElement</key>
	<true/>
	<key>LSApplicationCategoryType</key>
	<string>public.app-category.utilities</string>
	<key>NSHighResolutionCapable</key>
	<true/>
	<key>NSHumanReadableCopyright</key>
	<string>Copyright (c) 2026 Alejandro Castaneda. MIT License.</string>
</dict>
</plist>
`
}

// appBundle returns the files of imon.app (paths relative to its parent folder).
func appBundle(ver string, executable []byte) []zipEntry {
	return []zipEntry{
		{name: "imon.app/Contents/Info.plist", data: []byte(infoPlist(ver)), mode: 0o644},
		{name: "imon.app/Contents/PkgInfo", data: []byte("APPL????"), mode: 0o644},
		{name: "imon.app/Contents/MacOS/imon", data: executable, mode: 0o755},
		{name: "imon.app/Contents/Resources/imon.icns", data: icon.ICNS(), mode: 0o644},
		{name: "imon.app/Contents/Resources/imon-guide.pdf", data: help.PDFFor(help.MacOS, ver), mode: 0o644},
		{name: "imon.app/Contents/Resources/" + videoName, data: readFile(filepath.Join(root, "packaging", "video", videoName)), mode: 0o644},
	}
}

// buildMacApp builds imon.app (universal: Intel and Apple silicon) and the
// disk image imon-<v>-macos.dmg. Its menu bar icon uses Apple's Cocoa
// framework through cgo, so this needs a Mac with Xcode's command line tools
// (the release workflow runs it on macOS); elsewhere it is skipped.
func buildMacApp(ver, work string) {
	if runtime.GOOS != "darwin" {
		fmt.Println("  imon.app: skipped (it is built on macOS: its menu bar icon needs Apple's frameworks)")
		return
	}
	var thin [][]byte
	for _, t := range []struct{ goarch, clang string }{{"amd64", "x86_64"}, {"arm64", "arm64"}} {
		out := filepath.Join(work, "darwin-app-"+t.goarch, "imon")
		goBuild("darwin", t.goarch, "./cmd/imon", out, ver, false, "CGO_ENABLED=1", "CC=clang -arch "+t.clang)
		thin = append(thin, readFile(out))
	}
	fat, err := universal(thin...)
	check(err)
	stage := filepath.Join(work, "macos-app")
	for _, e := range appBundle(ver, fat) {
		p := filepath.Join(stage, filepath.FromSlash(e.name))
		check(os.MkdirAll(filepath.Dir(p), 0o755))
		check(os.WriteFile(p, e.data, e.mode))
	}
	app := filepath.Join(stage, "imon.app")
	run("codesign", "--force", "--deep", "--sign", "-", app) // ad-hoc signature: free, lets the app run
	check(os.Symlink("/Applications", filepath.Join(stage, "Applications")))
	dmg := filepath.Join(dist, fmt.Sprintf("imon-%s-macos.dmg", ver))
	os.Remove(dmg)
	run("hdiutil", "create", "-volname", "imon "+ver, "-srcfolder", stage, "-ov", "-format", "UDZO", dmg)
	fmt.Printf("  -> %s\n", filepath.Base(dmg))
	// the same app in a zip (ditto keeps the signature and the permissions)
	zip := filepath.Join(dist, fmt.Sprintf("imon-%s-macos-app.zip", ver))
	os.Remove(zip)
	cmd := exec.Command("ditto", "-c", "-k", "--keepParent", app, zip)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	check(cmd.Run())
	fmt.Printf("  -> %s\n", filepath.Base(zip))
}
