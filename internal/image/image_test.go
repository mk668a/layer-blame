package image

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
)

func tarLayer(t *testing.T, files map[string][]byte) v1.Layer {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, content := range files {
		if err := tw.WriteHeader(&tar.Header{
			Name: name, Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	l, err := tarball.LayerFromReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestFromImageMapsLayersAndCapturesDB(t *testing.T) {
	apkDB := []byte("P:python3\nF:usr/bin\nR:python3.11\n")
	l1 := tarLayer(t, map[string][]byte{
		"usr/bin/python3.11":   bytes.Repeat([]byte("x"), 1000),
		"lib/apk/db/installed": apkDB,
	})
	l2 := tarLayer(t, map[string][]byte{
		"app/server": bytes.Repeat([]byte("y"), 2000),
	})

	img, err := mutate.Append(empty.Image,
		mutate.Addendum{Layer: l1, History: v1.History{CreatedBy: "RUN apk add python3"}},
		mutate.Addendum{Layer: l2, History: v1.History{CreatedBy: "COPY . /app"}},
	)
	if err != nil {
		t.Fatal(err)
	}

	parsed, db, err := FromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Layers) != 2 {
		t.Fatalf("layers = %d; want 2", len(parsed.Layers))
	}
	if got := parsed.Layers[0].CreatedBy; got != "RUN apk add python3" {
		t.Errorf("layer0 created_by = %q", got)
	}
	if got := parsed.Layers[1].CreatedBy; got != "COPY . /app" {
		t.Errorf("layer1 created_by = %q", got)
	}
	if got := parsed.Layers[1].Size; got != 2000 {
		t.Errorf("layer1 size = %d; want 2000", got)
	}
	if !bytes.Equal(db.ApkInstalled, apkDB) {
		t.Errorf("apk DB not captured; got %q", db.ApkInstalled)
	}

	// Round-trip through a written tarball to exercise LoadImage's reader.
	p := filepath.Join(t.TempDir(), "img.tar")
	ref, err := name.ParseReference("layer-blame.test/img:latest")
	if err != nil {
		t.Fatal(err)
	}
	if err := tarball.WriteToFile(p, ref, img); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	parsed2, _, err := LoadImage(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed2.Layers) != 2 {
		t.Errorf("round-trip layers = %d; want 2", len(parsed2.Layers))
	}
}

func TestWalkLayerHandlesWhiteout(t *testing.T) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	// a regular file and a whiteout marker deleting var/cache/old
	_ = tw.WriteHeader(&tar.Header{Name: "usr/bin/keep", Mode: 0o644, Size: 5, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("hello"))
	_ = tw.WriteHeader(&tar.Header{Name: "var/cache/.wh.old", Mode: 0o644, Size: 0, Typeflag: tar.TypeReg})
	_ = tw.Close()

	db := &DBFiles{DpkgLists: map[string][]byte{}}
	files, err := walkLayer(bytes.NewReader(buf.Bytes()), db)
	if err != nil {
		t.Fatal(err)
	}
	var reg, wh int
	for _, f := range files {
		if f.Whiteout {
			wh++
			if f.Path != "var/cache/old" {
				t.Errorf("whiteout target = %q; want var/cache/old", f.Path)
			}
		} else {
			reg++
		}
	}
	if reg != 1 || wh != 1 {
		t.Errorf("got reg=%d wh=%d; want 1/1", reg, wh)
	}
}
