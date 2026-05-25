// Package image loads a container image (a "docker save" tarball or OCI
// layout) into plain in-memory layer data, with no Docker daemon required.
//
// It is a thin adapter over google/go-containerregistry: the rest of
// layer-blame sees only the simple structs below, so the attribution logic
// stays testable against synthetic data.
package image

import (
	"archive/tar"
	"fmt"
	"io"
	"path"
	"strings"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/mk668a/layer-blame/internal/pkgdb"
)

const (
	apkDBPath   = "lib/apk/db/installed"
	dpkgInfoDir = "var/lib/dpkg/info/"
)

// FileEntry is a single path added (or, if Whiteout, deleted) by a layer.
type FileEntry struct {
	Path     string // normalized, no leading slash
	Size     int64  // uncompressed bytes; 0 for whiteouts and non-regular entries
	Whiteout bool   // true if this entry marks a deletion (.wh. marker)
}

// Layer is one image layer: its filesystem diff plus the Dockerfile
// instruction (created_by) that produced it.
type Layer struct {
	Index     int
	DiffID    string
	CreatedBy string
	Files     []FileEntry
	Size      int64 // sum of added (non-whiteout) file sizes
}

// Image is the ordered set of non-empty layers.
type Image struct {
	Layers []Layer
}

// DBFiles holds the raw package-database files captured while walking the
// layers, merged across layers (later layers overwrite earlier ones).
type DBFiles struct {
	ApkInstalled []byte            // content of lib/apk/db/installed
	DpkgLists    map[string][]byte // <pkg>.list basename -> content
}

// LoadImage reads an image tarball / OCI layout from disk.
func LoadImage(p string) (*Image, *DBFiles, error) {
	img, err := tarball.ImageFromPath(p, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("open image %q: %w", p, err)
	}
	return FromImage(img)
}

// FromImage extracts layer data from an already-loaded v1.Image. Split out
// from LoadImage so tests can construct images in memory.
func FromImage(img v1.Image) (*Image, *DBFiles, error) {
	cfg, err := img.ConfigFile()
	if err != nil {
		return nil, nil, fmt.Errorf("read image config: %w", err)
	}
	layers, err := img.Layers()
	if err != nil {
		return nil, nil, fmt.Errorf("read image layers: %w", err)
	}

	createdBys := nonEmptyCreatedBys(cfg)
	out := &Image{}
	db := &DBFiles{DpkgLists: make(map[string][]byte)}

	for i, l := range layers {
		rc, err := l.Uncompressed()
		if err != nil {
			return nil, nil, fmt.Errorf("layer %d: uncompress: %w", i, err)
		}
		files, err := walkLayer(rc, db)
		rc.Close()
		if err != nil {
			return nil, nil, fmt.Errorf("layer %d: walk: %w", i, err)
		}

		var size int64
		for _, f := range files {
			if !f.Whiteout {
				size += f.Size
			}
		}
		cb := ""
		if i < len(createdBys) {
			cb = createdBys[i]
		}
		did, _ := l.DiffID()
		out.Layers = append(out.Layers, Layer{
			Index:     i,
			DiffID:    did.String(),
			CreatedBy: cb,
			Files:     files,
			Size:      size,
		})
	}
	return out, db, nil
}

// nonEmptyCreatedBys returns created_by strings for layers that actually carry
// a filesystem diff, in order. Empty layers (ENV, CMD, LABEL, ...) carry no
// diff and are excluded so the slice aligns 1:1 with img.Layers().
func nonEmptyCreatedBys(cfg *v1.ConfigFile) []string {
	var out []string
	for _, h := range cfg.History {
		if h.EmptyLayer {
			continue
		}
		out = append(out, h.CreatedBy)
	}
	return out
}

// walkLayer reads one uncompressed layer tar, returning its file entries and
// capturing any package-database files into db.
func walkLayer(r io.Reader, db *DBFiles) ([]FileEntry, error) {
	tr := tar.NewReader(r)
	var files []FileEntry
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		base := path.Base(hdr.Name)
		if strings.HasPrefix(base, ".wh.") {
			target := path.Join(path.Dir(hdr.Name), strings.TrimPrefix(base, ".wh."))
			files = append(files, FileEntry{Path: pkgdb.NormPath(target), Whiteout: true})
			continue
		}

		fi := hdr.FileInfo()
		if fi.IsDir() {
			continue
		}
		norm := pkgdb.NormPath(hdr.Name)

		if fi.Mode().IsRegular() {
			switch {
			case norm == apkDBPath:
				b, err := io.ReadAll(tr)
				if err != nil {
					return nil, err
				}
				db.ApkInstalled = b
			case strings.HasPrefix(norm, dpkgInfoDir) && strings.HasSuffix(norm, ".list"):
				b, err := io.ReadAll(tr)
				if err != nil {
					return nil, err
				}
				db.DpkgLists[path.Base(norm)] = b
			}
		}
		files = append(files, FileEntry{Path: norm, Size: hdr.Size})
	}
	return files, nil
}
