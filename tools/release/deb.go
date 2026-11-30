package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"
)

// debFile is one file of a Debian package (path without the leading "/").
type debFile struct {
	path string
	data []byte
	mode int64
}

// debPackage describes a .deb: what "Install with Linux" on a Chromebook
// (and apt / dpkg on Debian and Ubuntu) installs.
type debPackage struct {
	name, version, arch, maintainer, homepage, section, description string
	recommends                                                      string
	files                                                           []debFile
	postinst, postrm                                                string
}

// build returns the .deb file: an ar archive of debian-binary,
// control.tar.gz and data.tar.gz, as dpkg-deb writes it.
func (p debPackage) build(stamp time.Time) ([]byte, error) {
	var size int64
	var sums strings.Builder
	files := append([]debFile(nil), p.files...)
	sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })
	for _, f := range files {
		size += int64(len(f.data))
		sum := md5.Sum(f.data)
		fmt.Fprintf(&sums, "%s  %s\n", hex.EncodeToString(sum[:]), f.path)
	}
	control := fmt.Sprintf("Package: %s\nVersion: %s\nArchitecture: %s\nMaintainer: %s\nInstalled-Size: %d\nSection: %s\nPriority: optional\nHomepage: %s\n",
		p.name, p.version, p.arch, p.maintainer, (size+1023)/1024, p.section, p.homepage)
	if p.recommends != "" {
		control += "Recommends: " + p.recommends + "\n"
	}
	control += "Description: " + p.description + "\n"
	controlFiles := []debFile{{"control", []byte(control), 0o644}, {"md5sums", []byte(sums.String()), 0o644}}
	if p.postinst != "" {
		controlFiles = append(controlFiles, debFile{"postinst", []byte(p.postinst), 0o755})
	}
	if p.postrm != "" {
		controlFiles = append(controlFiles, debFile{"postrm", []byte(p.postrm), 0o755})
	}
	controlTar, err := tarGz(controlFiles, stamp, false)
	if err != nil {
		return nil, err
	}
	dataTar, err := tarGz(files, stamp, true)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.WriteString("!<arch>\n")
	for _, m := range []struct {
		name string
		data []byte
	}{{"debian-binary", []byte("2.0\n")}, {"control.tar.gz", controlTar}, {"data.tar.gz", dataTar}} {
		fmt.Fprintf(&out, "%-16s%-12d%-6d%-6d%-8s%-10d`\n", m.name, stamp.Unix(), 0, 0, "100644", len(m.data))
		out.Write(m.data)
		if len(m.data)%2 == 1 {
			out.WriteByte('\n')
		}
	}
	return out.Bytes(), nil
}

// tarGz packs files under "./", owned by root; withDirs adds their folders.
func tarGz(files []debFile, stamp time.Time, withDirs bool) ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	header := func(name string, typ byte, mode, size int64) *tar.Header {
		return &tar.Header{Name: name, Typeflag: typ, Mode: mode, Size: size, ModTime: stamp, Uname: "root", Gname: "root", Format: tar.FormatGNU}
	}
	if withDirs {
		dirs := map[string]bool{}
		var list []string
		for _, f := range files {
			for d := path.Dir(f.path); d != "." && !dirs[d]; d = path.Dir(d) {
				dirs[d] = true
				list = append(list, d)
			}
		}
		sort.Strings(list) // parents first
		if err := tw.WriteHeader(header("./", tar.TypeDir, 0o755, 0)); err != nil {
			return nil, err
		}
		for _, d := range list {
			if err := tw.WriteHeader(header("./"+d+"/", tar.TypeDir, 0o755, 0)); err != nil {
				return nil, err
			}
		}
	}
	for _, f := range files {
		if err := tw.WriteHeader(header("./"+f.path, tar.TypeReg, f.mode, int64(len(f.data)))); err != nil {
			return nil, err
		}
		if _, err := tw.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Linux / Chromebook integration files.

const desktopEntry = `[Desktop Entry]
Type=Application
Name=imon
GenericName=Internet & website monitor
Comment=Monitors your internet connection and your websites
Exec=/usr/bin/imon
Icon=imon
Terminal=false
Categories=Network;Monitor;
Keywords=internet;uptime;website;monitor;availability;outage;
StartupNotify=false
`

// systemdUnit starts imon when Linux starts (turned on from imon's menu, or
// automatically the first time on a Chromebook).
const systemdUnit = `[Unit]
Description=imon - internet and website availability monitor
Documentation=https://github.com/kehsiaocuba-ux/imon
After=network-online.target

[Service]
Type=simple
ExecStart=/usr/bin/imon serve
Nice=10
Restart=on-failure
RestartSec=30

[Install]
WantedBy=default.target
`

const debPostinst = `#!/bin/sh
set -e
# show imon in the application menu (on a Chromebook: the launcher)
if command -v update-desktop-database >/dev/null 2>&1; then update-desktop-database -q /usr/share/applications || true; fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then gtk-update-icon-cache -q -t -f /usr/share/icons/hicolor || true; fi
exit 0
`

const debPostrm = `#!/bin/sh
set -e
if [ "$1" = "remove" ] || [ "$1" = "purge" ]; then
  if command -v update-desktop-database >/dev/null 2>&1; then update-desktop-database -q /usr/share/applications || true; fi
  if command -v gtk-update-icon-cache >/dev/null 2>&1; then gtk-update-icon-cache -q -t -f /usr/share/icons/hicolor || true; fi
fi
# your data (~/.config/imon) is kept; delete that folder to remove it
exit 0
`
