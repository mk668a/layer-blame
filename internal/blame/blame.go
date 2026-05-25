// Package blame performs the core JOIN: for each layer it groups added bytes
// by the package that owns each file, producing a per-layer attribution.
//
// Files with no owning package (COPY'd app files, build artifacts, or any
// image without a package DB) are reported individually by path, so a large
// unattributed file still surfaces as the culprit.
package blame

import (
	"sort"

	"github.com/mk668a/layer-blame/internal/image"
	"github.com/mk668a/layer-blame/internal/pkgdb"
)

// Contributor is one row of a layer's blame: a package (Pkg=true, Name is the
// package) or a single unattributed file (Pkg=false, Name is its path).
type Contributor struct {
	Name string
	Pkg  bool
	Size int64
}

// LayerBlame is the attribution for a single layer.
type LayerBlame struct {
	Index      int
	CreatedBy  string
	TotalSize  int64
	AttribSize int64 // bytes attributed to a named package
	Top        []Contributor
}

// Report is the whole-image attribution.
type Report struct {
	Layers       []LayerBlame
	HasPackageDB bool
	TotalSize    int64
	AttribSize   int64
}

// Coverage is the fraction of added bytes attributed to a named package.
func (r *Report) Coverage() float64 {
	if r.TotalSize == 0 {
		return 0
	}
	return float64(r.AttribSize) / float64(r.TotalSize)
}

// Blame computes per-layer attribution against idx, keeping the topN largest
// contributors per layer. A nil or empty idx yields file-level fallback.
func Blame(img *image.Image, idx *pkgdb.Index, topN int) *Report {
	if topN <= 0 {
		topN = 5
	}
	rep := &Report{HasPackageDB: idx != nil && idx.Len() > 0}

	for _, l := range img.Layers {
		lb := LayerBlame{Index: l.Index, CreatedBy: l.CreatedBy}
		pkgSizes := make(map[string]int64)
		var unattributed []Contributor

		for _, f := range l.Files {
			if f.Whiteout || f.Size == 0 {
				continue
			}
			lb.TotalSize += f.Size

			var owner string
			var ok bool
			if idx != nil {
				owner, ok = idx.Lookup(f.Path)
			}
			if ok && owner != "" {
				pkgSizes[owner] += f.Size
				lb.AttribSize += f.Size
			} else {
				unattributed = append(unattributed, Contributor{Name: "/" + f.Path, Size: f.Size})
			}
		}

		contribs := make([]Contributor, 0, len(pkgSizes)+len(unattributed))
		for name, sz := range pkgSizes {
			contribs = append(contribs, Contributor{Name: name, Pkg: true, Size: sz})
		}
		contribs = append(contribs, unattributed...)
		sort.Slice(contribs, func(i, j int) bool {
			if contribs[i].Size != contribs[j].Size {
				return contribs[i].Size > contribs[j].Size
			}
			return contribs[i].Name < contribs[j].Name
		})
		if len(contribs) > topN {
			contribs = contribs[:topN]
		}
		lb.Top = contribs

		rep.Layers = append(rep.Layers, lb)
		rep.TotalSize += lb.TotalSize
		rep.AttribSize += lb.AttribSize
	}
	return rep
}
