package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mk668a/layer-blame/internal/blame"
)

func sampleReport() *blame.Report {
	return &blame.Report{
		HasPackageDB: true,
		TotalSize:    1550,
		AttribSize:   1500,
		Layers: []blame.LayerBlame{{
			Index: 0, CreatedBy: "RUN apk add python3", TotalSize: 1550, AttribSize: 1500,
			Top: []blame.Contributor{
				{Name: "python3", Pkg: true, Size: 1500},
				{Name: "/app/config.json", Pkg: false, Size: 50},
			},
		}},
	}
}

func TestRenderNoColor(t *testing.T) {
	var b bytes.Buffer
	Render(&b, sampleReport(), false)
	out := b.String()
	if strings.Contains(out, "\x1b[") {
		t.Errorf("expected no ANSI escapes, got:\n%s", out)
	}
	for _, want := range []string{"python3", "RUN apk add python3", "/app/config.json", "pkg", "file", "attribution: 97%"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestRenderColorHighlightsLargest(t *testing.T) {
	var b bytes.Buffer
	Render(&b, sampleReport(), true)
	if !strings.Contains(b.String(), ansiRed) {
		t.Error("expected red highlight on largest contributor")
	}
}

func TestRenderNoDBNote(t *testing.T) {
	var b bytes.Buffer
	Render(&b, &blame.Report{HasPackageDB: false, TotalSize: 100,
		Layers: []blame.LayerBlame{{Index: 0, CreatedBy: "COPY . /app", TotalSize: 100,
			Top: []blame.Contributor{{Name: "/app/x", Size: 100}}}}}, false)
	if !strings.Contains(b.String(), "no apk/dpkg database found") {
		t.Errorf("expected no-DB note, got:\n%s", b.String())
	}
}

func TestCleanInstruction(t *testing.T) {
	if got := cleanInstruction(""); got != "(no instruction recorded)" {
		t.Errorf("empty -> %q", got)
	}
	// Whitespace (including newlines/tabs) collapses to single spaces.
	if got := cleanInstruction("RUN  apt-get\tupdate\n  && apt-get install"); got != "RUN apt-get update && apt-get install" {
		t.Errorf("collapse -> %q", got)
	}
	// Long instructions are truncated with an ellipsis.
	long := "RUN " + strings.Repeat("x", 200)
	got := cleanInstruction(long)
	if r := []rune(got); len(r) != maxInstrLen || r[len(r)-1] != '…' {
		t.Errorf("truncate -> len %d, last %q", len(r), string(r[len(r)-1]))
	}
}

func TestHumanBytes(t *testing.T) {
	cases := map[int64]string{
		512:     "512 B",
		1024:    "1.0 KB",
		1536:    "1.5 KB",
		1048576: "1.0 MB",
	}
	for n, want := range cases {
		if got := HumanBytes(n); got != want {
			t.Errorf("HumanBytes(%d) = %q; want %q", n, got, want)
		}
	}
}
