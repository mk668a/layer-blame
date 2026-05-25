// Command layer-blame attributes each Docker/OCI image layer's byte growth to
// the apk/dpkg package responsible — "git blame" for image layers.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"

	"github.com/mk668a/layer-blame/internal/blame"
	"github.com/mk668a/layer-blame/internal/image"
	"github.com/mk668a/layer-blame/internal/pkgdb"
	"github.com/mk668a/layer-blame/internal/render"
)

// Build metadata, overridden at release time via -ldflags (goreleaser sets these).
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

const usageText = `layer-blame — git blame for Docker image layers.

Attributes each layer's byte growth to the apk/dpkg package responsible,
so you can see *why* a layer is big, not just *what* is in it.

Usage:
  layer-blame [flags] <image.tar>

  <image.tar> is the output of:  docker save <image> -o image.tar
  (an OCI image layout directory also works). No Docker daemon is required.

Flags:
`

func main() {
	top := flag.Int("top", 5, "show the top N contributors per layer")
	noColor := flag.Bool("no-color", false, "disable ANSI color output")
	showVersion := flag.Bool("version", false, "print version information and exit")
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, usageText)
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Printf("layer-blame %s (commit %s, built %s)\n", version, commit, date)
		return
	}

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *top, *noColor); err != nil {
		fmt.Fprintf(os.Stderr, "layer-blame: %v\n", err)
		os.Exit(1)
	}
}

func run(path string, top int, noColor bool) error {
	img, db, err := image.LoadImage(path)
	if err != nil {
		return err
	}

	idx := pkgdb.NewIndex()
	if len(db.ApkInstalled) > 0 {
		if err := pkgdb.ParseApkInstalled(bytes.NewReader(db.ApkInstalled), idx); err != nil {
			return fmt.Errorf("parse apk database: %w", err)
		}
	}
	for name, content := range db.DpkgLists {
		if err := pkgdb.ParseDpkgList(name, bytes.NewReader(content), idx); err != nil {
			return fmt.Errorf("parse dpkg list %s: %w", name, err)
		}
	}

	rep := blame.Blame(img, idx, top)
	color := !noColor && os.Getenv("NO_COLOR") == "" && isTTY(os.Stdout)
	render.Render(os.Stdout, rep, color)
	return nil
}

func isTTY(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
