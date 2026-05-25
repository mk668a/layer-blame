package blame

import (
	"testing"

	"github.com/mk668a/layer-blame/internal/image"
	"github.com/mk668a/layer-blame/internal/pkgdb"
)

func TestBlameAttributesPackages(t *testing.T) {
	idx := pkgdb.NewIndex()
	idx.Add("usr/bin/python3.11", "python3")
	idx.Add("usr/lib/libpython3.so", "python3")
	idx.Add("usr/bin/curl", "curl")

	img := &image.Image{Layers: []image.Layer{{
		Index: 0, CreatedBy: "RUN apk add python3 curl",
		Files: []image.FileEntry{
			{Path: "usr/bin/python3.11", Size: 1000},
			{Path: "usr/lib/libpython3.so", Size: 500},
			{Path: "usr/bin/curl", Size: 200},
			{Path: "app/config.json", Size: 50}, // unattributed
		},
	}}}

	rep := Blame(img, idx, 5)
	if !rep.HasPackageDB {
		t.Fatal("HasPackageDB = false; want true")
	}
	l := rep.Layers[0]
	if l.TotalSize != 1750 {
		t.Errorf("TotalSize = %d; want 1750", l.TotalSize)
	}
	if l.Top[0].Name != "python3" || l.Top[0].Size != 1500 || !l.Top[0].Pkg {
		t.Errorf("Top[0] = %+v; want python3/1500/pkg", l.Top[0])
	}
	if l.Top[1].Name != "curl" {
		t.Errorf("Top[1] = %+v; want curl", l.Top[1])
	}
	if last := l.Top[2]; last.Pkg || last.Name != "/app/config.json" || last.Size != 50 {
		t.Errorf("Top[2] = %+v; want unattributed /app/config.json/50", last)
	}
	// 1700 of 1750 bytes attributed.
	if c := rep.Coverage(); c < 0.97 || c > 0.98 {
		t.Errorf("Coverage = %.3f; want ~0.971", c)
	}
}

func TestBlameNoDBFallsBackToFiles(t *testing.T) {
	img := &image.Image{Layers: []image.Layer{{
		Index: 0, CreatedBy: "COPY . /app",
		Files: []image.FileEntry{
			{Path: "app/big.bin", Size: 9000},
			{Path: "app/small.txt", Size: 10},
		},
	}}}

	rep := Blame(img, pkgdb.NewIndex(), 5)
	if rep.HasPackageDB {
		t.Fatal("HasPackageDB = true; want false")
	}
	top := rep.Layers[0].Top[0]
	if top.Pkg || top.Name != "/app/big.bin" || top.Size != 9000 {
		t.Errorf("Top[0] = %+v; want unattributed /app/big.bin/9000", top)
	}
	if rep.Coverage() != 0 {
		t.Errorf("Coverage = %.3f; want 0", rep.Coverage())
	}
}

func TestBlameIgnoresWhiteoutAndZero(t *testing.T) {
	img := &image.Image{Layers: []image.Layer{{
		Index: 0, CreatedBy: "RUN rm -rf /var/cache",
		Files: []image.FileEntry{
			{Path: "var/cache/apk", Whiteout: true},
			{Path: "usr/share/empty", Size: 0},
			{Path: "usr/bin/x", Size: 5},
		},
	}}}

	rep := Blame(img, pkgdb.NewIndex(), 5)
	if rep.Layers[0].TotalSize != 5 {
		t.Errorf("TotalSize = %d; want 5", rep.Layers[0].TotalSize)
	}
	if len(rep.Layers[0].Top) != 1 {
		t.Errorf("Top len = %d; want 1", len(rep.Layers[0].Top))
	}
}

func TestBlameTopNLimit(t *testing.T) {
	files := make([]image.FileEntry, 0, 10)
	for i := 0; i < 10; i++ {
		files = append(files, image.FileEntry{Path: "f" + string(rune('0'+i)), Size: int64(i + 1)})
	}
	img := &image.Image{Layers: []image.Layer{{Index: 0, Files: files}}}
	rep := Blame(img, pkgdb.NewIndex(), 3)
	if len(rep.Layers[0].Top) != 3 {
		t.Errorf("Top len = %d; want 3", len(rep.Layers[0].Top))
	}
	if rep.Layers[0].Top[0].Size != 10 {
		t.Errorf("largest = %d; want 10", rep.Layers[0].Top[0].Size)
	}
}
