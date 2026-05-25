// Package pkgdb parses Alpine (apk) and Debian (dpkg) installed-file
// databases into a file -> owning-package index.
//
// This index is the JOIN key that lets layer-blame attribute a layer's
// added bytes to the package responsible for them.
package pkgdb

import (
	"bufio"
	"io"
	"path"
	"path/filepath"
	"strings"
)

// Index maps a normalized file path to the name of the package that owns it.
type Index struct {
	files map[string]string
}

// NewIndex returns an empty Index.
func NewIndex() *Index { return &Index{files: make(map[string]string)} }

// Add records that path p is owned by package pkg. Later writes win, which
// matches how package databases are rebuilt across image layers.
func (i *Index) Add(p, pkg string) { i.files[NormPath(p)] = pkg }

// Lookup returns the owning package for p, if known.
func (i *Index) Lookup(p string) (string, bool) {
	pkg, ok := i.files[NormPath(p)]
	return pkg, ok
}

// Len reports how many files are indexed.
func (i *Index) Len() int { return len(i.files) }

// NormPath canonicalizes a path so tar entries ("./usr/bin/x", "usr/bin/x")
// and DB entries ("/usr/bin/x") compare equal: no leading slash, cleaned.
func NormPath(p string) string {
	p = strings.TrimPrefix(p, "./")
	p = strings.TrimPrefix(p, "/")
	if p == "" {
		return ""
	}
	return path.Clean(p)
}

// ParseApkInstalled reads an Alpine /lib/apk/db/installed database.
//
// The format is line-keyed within blank-line-separated package records:
//
//	P:<package name>
//	F:<directory>      (sets the current directory, relative, no leading /)
//	R:<file>           (a regular file inside the current directory)
//
// Full path = <directory>/<file>. Unknown keys are ignored.
func ParseApkInstalled(r io.Reader, idx *Index) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var pkg, dir string
	for sc.Scan() {
		line := sc.Text()
		if len(line) < 2 || line[1] != ':' {
			continue
		}
		val := line[2:]
		switch line[0] {
		case 'P':
			pkg = val
			dir = ""
		case 'F':
			dir = val
		case 'R':
			if pkg == "" {
				continue
			}
			full := val
			if dir != "" {
				full = dir + "/" + val
			}
			idx.Add(full, pkg)
		}
	}
	return sc.Err()
}

// ParseDpkgList reads one Debian /var/lib/dpkg/info/<pkg>.list file, whose
// every line is an absolute path owned by the package. The package name is
// derived from filename (minus ".list" and any ":arch" multiarch suffix).
func ParseDpkgList(filename string, r io.Reader, idx *Index) error {
	pkg := dpkgPkgName(filename)
	if pkg == "" {
		return nil
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		p := strings.TrimSpace(sc.Text())
		if p == "" || p == "/." {
			continue
		}
		idx.Add(p, pkg)
	}
	return sc.Err()
}

func dpkgPkgName(filename string) string {
	base := filepath.Base(filename)
	base = strings.TrimSuffix(base, ".list")
	if i := strings.IndexByte(base, ':'); i >= 0 {
		base = base[:i]
	}
	return base
}
