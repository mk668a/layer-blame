package pkgdb

import (
	"strings"
	"testing"
)

func TestParseApkInstalled(t *testing.T) {
	const db = `C:Q1examplechecksum=
P:musl
V:1.2.4-r2
F:lib
R:libc.musl-x86_64.so.1
F:usr/bin
R:getconf

P:python3
V:3.11.6-r0
F:usr/bin
R:python3.11
F:usr/lib/python3.11
R:os.py
`
	idx := NewIndex()
	if err := ParseApkInstalled(strings.NewReader(db), idx); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"lib/libc.musl-x86_64.so.1": "musl",
		"usr/bin/getconf":           "musl",
		"usr/bin/python3.11":        "python3",
		"usr/lib/python3.11/os.py":  "python3",
	}
	for p, w := range want {
		if got, ok := idx.Lookup(p); !ok || got != w {
			t.Errorf("Lookup(%q) = %q, %v; want %q", p, got, ok, w)
		}
	}
	if _, ok := idx.Lookup("does/not/exist"); ok {
		t.Error("unexpected hit for unknown path")
	}
}

func TestParseDpkgList(t *testing.T) {
	idx := NewIndex()
	if err := ParseDpkgList("libc6:amd64.list", strings.NewReader(
		"/.\n/usr\n/usr/bin\n/usr/bin/iconv\n/lib/x86_64-linux-gnu/libc.so.6\n"), idx); err != nil {
		t.Fatal(err)
	}
	if err := ParseDpkgList("python3.11.list", strings.NewReader("/usr/bin/python3.11\n"), idx); err != nil {
		t.Fatal(err)
	}
	// :arch suffix is stripped from the package name.
	if got, _ := idx.Lookup("usr/bin/iconv"); got != "libc6" {
		t.Errorf("iconv -> %q; want libc6", got)
	}
	// Leading slash in the lookup arg is normalized.
	if got, _ := idx.Lookup("/usr/bin/python3.11"); got != "python3.11" {
		t.Errorf("python3.11 -> %q; want python3.11", got)
	}
}

func TestNormPath(t *testing.T) {
	cases := map[string]string{
		"/usr/bin/x":  "usr/bin/x",
		"./usr/bin/x": "usr/bin/x",
		"usr/bin/x":   "usr/bin/x",
		"usr//bin/x":  "usr/bin/x",
		"/":           "",
	}
	for in, want := range cases {
		if got := NormPath(in); got != want {
			t.Errorf("NormPath(%q) = %q; want %q", in, got, want)
		}
	}
}
