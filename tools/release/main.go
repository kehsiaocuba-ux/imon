// Command release builds the imon downloads.
//
//	go run ./tools/release                       # everything, into dist/
//	go run ./tools/release -targets windows
//	go run ./tools/release -version 2.1.0
//
// It runs on any OS (Go cross-compiles; no C compiler is needed):
//
//	dist/imon-<v>-windows-x64.zip       the Windows app (imon.exe) + imon-cli.exe + README + LICENSE
//	dist/imon-<v>-windows-arm64.zip
//	dist/imon-<v>-windows-setup.exe     the installer, when IMON_ISCC names the Inno Setup compiler
//	dist/imon-<v>-macos.dmg             imon.app (menu bar app), universal (Intel + Apple silicon):
//	                                    built on macOS only (cgo + Cocoa); also as imon-<v>-macos-app.zip
//	dist/imon-cli-<v>-macos.tar.gz      command line, universal (Intel + Apple silicon)
//	dist/imon_<v>_amd64.deb, _arm64.deb, _armhf.deb  Chromebooks (Linux) and Debian / Ubuntu:
//	                                    the app (window in the browser) + imon-cli
//	dist/imon-<v>-linux-x64.tar.gz, -arm64, -armhf   the same for other Linux systems
//	dist/SHA256SUMS.txt
//	dist/imon.ico, dist/windows-*/      for the Windows installer (packaging/windows/imon.iss)
//	dist/VERSION                        the version that was built
//
// The Windows executables get the icon, version details and a manifest
// (modern controls, sharp text on high-DPI screens); imon.exe is a windowed
// application (no console).
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/help"
	"github.com/kehsiaocuba-ux/imon/internal/icon"
	"github.com/kehsiaocuba-ux/imon/internal/version"
)

const module = "github.com/kehsiaocuba-ux/imon"

var (
	root      string
	dist      string
	verbose   bool
	buildTags string
)

// signInIDs are the application IDs for "Sign in with Google / Microsoft /
// Yahoo" built into the downloads, from these environment variables (the
// release workflow takes them from the repository's secrets). Without them
// the email settings offer app passwords only. See docs/email-sign-in.md.
var signInIDs = []struct{ env, variable string }{
	{"IMON_GOOGLE_CLIENT_ID", "GoogleClientID"},
	{"IMON_GOOGLE_CLIENT_SECRET", "GoogleClientSecret"},
	{"IMON_MICROSOFT_CLIENT_ID", "MicrosoftClientID"},
	{"IMON_YAHOO_CLIENT_ID", "YahooClientID"},
	{"IMON_YAHOO_CLIENT_SECRET", "YahooClientSecret"},
}

func main() {
	ver := flag.String("version", "", "version to build (default: $IMON_VERSION, a v* git tag in $GITHUB_REF_NAME, or "+version.Version+")")
	targets := flag.String("targets", "windows,macos,linux", "comma-separated: windows, macos, linux (also the Chromebook packages)")
	out := flag.String("out", "dist", "output directory")
	flag.BoolVar(&verbose, "v", false, "print the build commands")
	flag.StringVar(&buildTags, "tags", "", "Go build tags (imontest: a test build with fake sign-in providers)")
	flag.Parse()

	wd, err := os.Getwd()
	check(err)
	root = wd
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		fatal("run this from the repository root (where go.mod is)")
	}
	dist, err = filepath.Abs(*out)
	check(err)
	v := resolveVersion(*ver)
	fmt.Printf("Building imon %s into %s\n", v, dist)
	var ids []string
	for _, id := range signInIDs {
		if os.Getenv(id.env) != "" {
			ids = append(ids, id.env)
		}
	}
	if len(ids) > 0 {
		fmt.Printf("Sign-in application IDs built in: %s\n", strings.Join(ids, ", "))
	} else {
		fmt.Println("No sign-in application IDs (IMON_GOOGLE_CLIENT_ID...): the email settings offer app passwords only.")
	}
	check(os.MkdirAll(dist, 0o755))
	check(os.WriteFile(filepath.Join(dist, "VERSION"), []byte(v+"\n"), 0o644)) // read by the release workflow
	work, err := os.MkdirTemp("", "imon-release-")
	check(err)
	defer os.RemoveAll(work)

	for _, t := range strings.Split(*targets, ",") {
		switch strings.TrimSpace(t) {
		case "windows":
			buildWindows(v, work)
			buildInstaller(v)
		case "macos", "darwin":
			buildMacOS(v, work)
		case "linux", "chromebook", "chromeos":
			buildLinux(v, work)
		case "":
		default:
			fatal("unknown target " + t)
		}
	}
	writeChecksums()
	fmt.Println("Done.")
}

func resolveVersion(flagValue string) string {
	v := flagValue
	if v == "" {
		v = os.Getenv("IMON_VERSION")
	}
	if ref := os.Getenv("GITHUB_REF_NAME"); v == "" && strings.HasPrefix(ref, "v") && os.Getenv("GITHUB_REF_TYPE") == "tag" {
		v = ref
	}
	if v == "" {
		v = version.Version
	}
	return strings.TrimPrefix(v, "v")
}

// goBuild cross-compiles one command (./cmd/imon or ./cmd/imon-cli).
func goBuild(goos, goarch, pkg, output, ver string, gui bool, env ...string) {
	ldflags := "-s -w -X " + module + "/internal/version.Version=" + ver
	for _, id := range signInIDs {
		if v := os.Getenv(id.env); v != "" {
			ldflags += " -X " + module + "/internal/oauth." + id.variable + "=" + v
		}
	}
	if gui {
		ldflags += " -H windowsgui" // a window, no console
	}
	args := []string{"build", "-trimpath", "-ldflags", ldflags}
	if buildTags != "" {
		args = append(args, "-tags", buildTags)
	}
	args = append(args, "-o", output, pkg)
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	cmd.Env = append(append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=0"), env...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if verbose {
		fmt.Printf("  GOOS=%s GOARCH=%s go %s\n", goos, goarch, strings.Join(args, " "))
	}
	fmt.Printf("  compiling %s for %s/%s\n", strings.TrimPrefix(pkg, "./cmd/"), goos, goarch)
	check(cmd.Run())
}

func readFile(path string) []byte {
	b, err := os.ReadFile(path)
	check(err)
	return b
}

func fill(text, ver string) string { return strings.ReplaceAll(text, "@VERSION@", ver) }

func crlf(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
}

// videoName is the video of the command line examples (packaging/video,
// made with tools/video/make.py), shipped with the guide.
const videoName = "imon-cli-examples.mp4"

// writeGuide makes the guide of platform as PDF (imon-guide.pdf in the
// packages) and saves it in dist too (imon-<v>-guide-<platform>.pdf).
func writeGuide(platform, ver string) []byte {
	data := help.PDFFor(platform, ver)
	name := fmt.Sprintf("imon-%s-guide-%s.pdf", ver, platform)
	check(os.WriteFile(filepath.Join(dist, name), data, 0o644))
	fmt.Printf("  -> %s\n", name)
	return data
}

// --- Windows -----------------------------------------------------------------------

// buildWindowsExe builds one executable with its Windows resources embedded.
func buildWindowsExe(pkg, arch, output, ver, description, filename string, gui bool) {
	dir := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(pkg, "./")))
	sysoPath := filepath.Join(dir, "rsrc_windows_"+arch+".syso")
	obj, err := syso(windowsResources(ver, description, filename), arch)
	check(err)
	check(os.WriteFile(sysoPath, obj, 0o644))
	defer os.Remove(sysoPath)
	goBuild("windows", arch, pkg, output, ver, gui)
}

func buildWindows(ver, work string) {
	fmt.Println("Windows:")
	check(os.WriteFile(filepath.Join(dist, "imon.ico"), icon.ICO(icon.WindowsImages(icon.WindowsSizes)), 0o644))
	license := crlf(string(readFile(filepath.Join(root, "LICENSE"))))
	guide := writeGuide(help.Windows, ver)
	video := readFile(filepath.Join(root, "packaging", "video", videoName))
	for _, t := range []struct{ arch, label string }{{"amd64", "x64"}, {"arm64", "arm64"}} {
		app := filepath.Join(work, "windows-"+t.arch, "imon.exe")
		cli := filepath.Join(work, "windows-"+t.arch, "imon-cli.exe")
		buildWindowsExe("./cmd/imon", t.arch, app, ver, "imon - Internet and website availability monitor", "imon.exe", true)
		buildWindowsExe("./cmd/imon-cli", t.arch, cli, ver, "imon command line", "imon-cli.exe", false)
		name := fmt.Sprintf("imon-%s-windows-%s.zip", ver, t.label)
		writeZip(filepath.Join(dist, name), []zipEntry{
			{name: "imon.exe", data: readFile(app), mode: 0o755},
			{name: "imon-cli.exe", data: readFile(cli), mode: 0o755},
			{name: "imon-guide.pdf", data: guide, mode: 0o644},
			{name: videoName, data: video, mode: 0o644},
			{name: "README.txt", data: []byte(crlf(fill(readmeWindows, ver))), mode: 0o644},
			{name: "LICENSE.txt", data: []byte(license), mode: 0o644},
		})
		// plain executables too (the installer script packs dist/windows-<arch>/)
		dir := filepath.Join(dist, "windows-"+t.arch)
		check(os.MkdirAll(dir, 0o755))
		check(os.WriteFile(filepath.Join(dir, "imon.exe"), readFile(app), 0o755))
		check(os.WriteFile(filepath.Join(dir, "imon-cli.exe"), readFile(cli), 0o755))
		check(os.WriteFile(filepath.Join(dir, "imon-guide.pdf"), guide, 0o644))
		check(os.WriteFile(filepath.Join(dir, videoName), video, 0o644))
		fmt.Printf("  -> %s\n", name)
	}
}

// buildInstaller compiles the Windows installer with Inno Setup when
// IMON_ISCC names the compiler (e.g. "C:\Program Files (x86)\Inno Setup 6\ISCC.exe",
// or "wine ISCC.exe" elsewhere); the release workflow runs ISCC itself.
func buildInstaller(ver string) {
	command := strings.Fields(os.Getenv("IMON_ISCC"))
	if len(command) == 0 {
		return
	}
	if filepath.Base(dist) != "dist" || filepath.Dir(dist) != root {
		fmt.Println("  installer: skipped (packaging/windows/imon.iss expects the default output folder dist)")
		return
	}
	cmd := exec.Command(command[0], append(command[1:], "/Q", "/DAppVersion="+ver, "imon.iss")...)
	cmd.Dir = filepath.Join(root, "packaging", "windows")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	check(cmd.Run())
	fmt.Printf("  -> imon-%s-windows-setup.exe\n", ver)
}

// --- macOS -------------------------------------------------------------------------------

func buildMacOS(ver, work string) {
	fmt.Println("macOS (the app with its menu bar icon, and the command line):")
	buildMacApp(ver, work)
	var thin [][]byte
	for _, arch := range []string{"amd64", "arm64"} {
		out := filepath.Join(work, "darwin-"+arch, "imon-cli")
		goBuild("darwin", arch, "./cmd/imon-cli", out, ver, false)
		thin = append(thin, readFile(out))
	}
	fat, err := universal(thin...)
	check(err)
	bin := filepath.Join(work, "macos", "imon-cli")
	check(os.MkdirAll(filepath.Dir(bin), 0o755))
	check(os.WriteFile(bin, fat, 0o755))
	if runtime.GOOS == "darwin" {
		if _, err := exec.LookPath("codesign"); err == nil {
			run("codesign", "--force", "--sign", "-", "--identifier", bundleID+".cli", bin) // ad-hoc, free
		}
	}
	dir := fmt.Sprintf("imon-cli-%s-macos", ver)
	writeTarGz(filepath.Join(dist, dir+".tar.gz"), []zipEntry{
		{name: dir + "/imon-cli", data: readFile(bin), mode: 0o755},
		{name: dir + "/README.txt", data: []byte(fill(readmeMacCLI, ver)), mode: 0o644},
		{name: dir + "/imon-guide.pdf", data: writeGuide(help.MacOS, ver), mode: 0o644},
		{name: dir + "/LICENSE", data: readFile(filepath.Join(root, "LICENSE")), mode: 0o644},
	})
	fmt.Printf("  -> %s.tar.gz\n", dir)
}

// --- Linux and Chromebooks -----------------------------------------------------------------

// linuxArches: Intel / AMD, 64-bit ARM and 32-bit ARM (older ARM Chromebooks).
var linuxArches = []struct{ goarch, goarm, deb, label string }{
	{"amd64", "", "amd64", "x64"},
	{"arm64", "", "arm64", "arm64"},
	{"arm", "7", "armhf", "armhf"},
}

func buildLinux(ver, work string) {
	fmt.Println("Linux and Chromebooks (app + command line):")
	license := readFile(filepath.Join(root, "LICENSE"))
	readme := []byte(fill(readmeLinux, ver))
	guide := writeGuide(help.Linux, ver)
	video := readFile(filepath.Join(root, "packaging", "video", videoName))
	icons := map[int][]byte{}
	for _, size := range []int{48, 64, 128, 256, 512} {
		icons[size] = icon.PNG(size, icon.Windows)
	}
	for _, t := range linuxArches {
		var env []string
		if t.goarm != "" {
			env = append(env, "GOARM="+t.goarm)
		}
		app := filepath.Join(work, "linux-"+t.deb, "imon")
		cli := filepath.Join(work, "linux-"+t.deb, "imon-cli")
		goBuild("linux", t.goarch, "./cmd/imon", app, ver, false, env...)
		goBuild("linux", t.goarch, "./cmd/imon-cli", cli, ver, false, env...)

		// the .deb: double-click it in a Chromebook's Files app ("Install with Linux")
		files := []debFile{
			{"usr/bin/imon", readFile(app), 0o755},
			{"usr/bin/imon-cli", readFile(cli), 0o755},
			{"usr/share/applications/imon.desktop", []byte(desktopEntry), 0o644},
			{"usr/lib/systemd/user/imon.service", []byte(systemdUnit), 0o644},
			{"usr/share/doc/imon/copyright", license, 0o644},
			{"usr/share/doc/imon/README.txt", readme, 0o644},
			{"usr/share/doc/imon/imon-guide.pdf", guide, 0o644},
			{"usr/share/doc/imon/" + videoName, video, 0o644},
		}
		for size, png := range icons {
			files = append(files, debFile{fmt.Sprintf("usr/share/icons/hicolor/%dx%d/apps/imon.png", size, size), png, 0o644})
		}
		deb := debPackage{name: "imon", version: ver, arch: t.deb,
			maintainer: "Alejandro Castaneda <kehsiaocuba-ux@users.noreply.github.com>",
			homepage:   "https://github.com/kehsiaocuba-ux/imon", section: "net",
			description: "Internet and website availability monitor\n" +
				" imon checks your internet connection and your websites around the clock\n" +
				" and shows the state, incidents and reports in its window (shown by the\n" +
				" web browser; on a Chromebook by Chrome). Reports can be saved as PDF and\n" +
				" CSV and sent by email. Everything stays on this computer, in JSON files.",
			recommends: "libnotify-bin", // notify-send: alerts in the system notifications
			files:      files, postinst: debPostinst, postrm: debPostrm}
		data, err := deb.build(time.Now())
		check(err)
		name := fmt.Sprintf("imon_%s_%s.deb", ver, t.deb)
		check(os.WriteFile(filepath.Join(dist, name), data, 0o644))
		fmt.Printf("  -> %s\n", name)

		// the same as a plain archive, for other Linux systems
		dir := fmt.Sprintf("imon-%s-linux-%s", ver, t.label)
		writeTarGz(filepath.Join(dist, dir+".tar.gz"), []zipEntry{
			{name: dir + "/imon", data: readFile(app), mode: 0o755},
			{name: dir + "/imon-cli", data: readFile(cli), mode: 0o755},
			{name: dir + "/README.txt", data: readme, mode: 0o644},
			{name: dir + "/imon-guide.pdf", data: guide, mode: 0o644},
			{name: dir + "/" + videoName, data: video, mode: 0o644},
			{name: dir + "/LICENSE", data: license, mode: 0o644},
			{name: dir + "/imon.desktop", data: []byte(desktopEntry), mode: 0o644},
			{name: dir + "/imon.service", data: []byte(systemdUnit), mode: 0o644},
			{name: dir + "/imon.png", data: icons[256], mode: 0o644},
		})
		fmt.Printf("  -> %s.tar.gz\n", dir)
	}
}

// --- archives ----------------------------------------------------------------------------

type zipEntry struct {
	name string
	data []byte
	mode os.FileMode
}

func writeZip(path string, entries []zipEntry) {
	f, err := os.Create(path)
	check(err)
	defer f.Close()
	zw := zip.NewWriter(f)
	stamp := time.Now()
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate, Modified: stamp}
		h.SetMode(e.mode) // keeps the executable bit for macOS / Linux
		w, err := zw.CreateHeader(h)
		check(err)
		_, err = w.Write(e.data)
		check(err)
	}
	check(zw.Close())
}

func writeTarGz(path string, entries []zipEntry) {
	f, err := os.Create(path)
	check(err)
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	stamp := time.Now()
	dirs := map[string]bool{}
	for _, e := range entries {
		if d := filepath.ToSlash(filepath.Dir(e.name)); d != "." && !dirs[d] {
			dirs[d] = true
			check(tw.WriteHeader(&tar.Header{Name: d + "/", Mode: 0o755, Typeflag: tar.TypeDir, ModTime: stamp}))
		}
		check(tw.WriteHeader(&tar.Header{Name: e.name, Mode: int64(e.mode), Size: int64(len(e.data)), ModTime: stamp, Typeflag: tar.TypeReg}))
		_, err := tw.Write(e.data)
		check(err)
	}
	check(tw.Close())
	check(gz.Close())
}

func writeChecksums() {
	entries, err := os.ReadDir(dist)
	check(err)
	var lines []string
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !(strings.HasSuffix(n, ".zip") || strings.HasSuffix(n, ".tar.gz") || strings.HasSuffix(n, ".deb") || strings.HasSuffix(n, ".dmg") || strings.HasSuffix(n, "-setup.exe")) {
			continue
		}
		f, err := os.Open(filepath.Join(dist, n))
		check(err)
		h := sha256.New()
		_, err = io.Copy(h, f)
		f.Close()
		check(err)
		lines = append(lines, hex.EncodeToString(h.Sum(nil))+"  "+n)
	}
	sort.Strings(lines)
	check(os.WriteFile(filepath.Join(dist, "SHA256SUMS.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0o644))
}

func run(name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	check(cmd.Run())
}

func check(err error) {
	if err != nil {
		fatal(err.Error())
	}
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, "release:", msg)
	os.Exit(1)
}
