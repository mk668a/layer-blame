# layer-blame

**`git blame` for Docker image layers.** It tells you *why* a layer is big — which
**package** and which Dockerfile instruction are responsible for the bytes — not
just *what* files are inside it.

`docker history` shows you a layer is 95 MB. `dive` lets you browse its files.
Neither answers the question you actually have: *"which package put those bytes
here?"* `layer-blame` JOINs each layer's added files against the image's own
package databases (`apk` for Alpine, `dpkg` for Debian/Ubuntu) and attributes
every byte to an owner.

No Docker daemon required — it reads a `docker save` tarball (or an OCI layout)
directly.

```
$ docker save alpine:3.20 -o alpine.tar
$ layer-blame alpine.tar

Image total: 8.4 MB across 1 layers  ·  package attribution: 100%

Layer 0  8.4 MB  ADD alpine-minirootfs-3.20.10-aarch64.tar.gz /
      4.8 MB  libcrypto3                      pkg   ← the largest line is highlighted
    911.7 KB  libssl3                         pkg
    906.0 KB  busybox                         pkg
    706.5 KB  musl                            pkg
    327.1 KB  apk-tools                       pkg
```

## Why not just use dive?

[`dive`](https://github.com/wagoodman/dive) is an excellent interactive
*explorer* — it answers **what is in** a layer. `layer-blame` answers a different
question, **who is responsible for** a layer's size, as a non-interactive report
you can drop in CI or a size-budget review. They are complementary: dive for
browsing, layer-blame for attribution. (See dive issue
[#291](https://github.com/wagoodman/dive/issues/291) — "size breakdown by
package" — for the long-standing demand this fills.)

## Install

**Prebuilt binary** (Linux / macOS / Windows, amd64 + arm64) — grab the archive
for your platform from the [latest release](https://github.com/mk668a/layer-blame/releases/latest):

```sh
# example: Linux amd64
curl -sSfL https://github.com/mk668a/layer-blame/releases/latest/download/layer-blame_<version>_linux_amd64.tar.gz \
  | tar -xz layer-blame
./layer-blame --version
```

**With Go:**

```sh
go install github.com/mk668a/layer-blame@latest
```

**From source:**

```sh
git clone https://github.com/mk668a/layer-blame
cd layer-blame
go build -o layer-blame .
```

> **npm/Homebrew not published yet** — use a release binary, `go install`, or build from source.

## Usage

```sh
docker save <image> -o image.tar
layer-blame [flags] image.tar
```

| Flag | Default | Meaning |
|------|---------|---------|
| `--top N` | 5 | Show the top N contributors per layer |
| `--no-color` | false | Disable ANSI color (also honors `NO_COLOR` and non-TTY output) |
| `--version` | false | Print version, commit, and build date, then exit |

### Real-world example: where do Python's 137 MB go?

```
$ docker save python:3.12-slim -o py.tar
$ layer-blame --top 5 py.tar

Image total: 137.7 MB across 4 layers  ·  package attribution: 69%

Layer 0  95.8 MB  # debian.sh --arch 'arm64' out/ 'trixie' ...
     22.5 MB  libc6                           pkg
      9.1 MB  coreutils                       pkg
      7.4 MB  perl-base                       pkg
      7.3 MB  libssl3t64                      pkg
      6.6 MB  util-linux                      pkg

Layer 2  38.2 MB  RUN /bin/sh -c set -eux; savedAptMark="$(apt-mark showmanual)"; …
      6.3 MB  /usr/local/lib/libpython3.12.so.1.0                          file
      1.8 MB  /usr/local/lib/python3.12/ensurepip/_bundled/pip-...whl       file
      1.1 MB  /usr/local/lib/python3.12/lib-dynload/unicodedata...so        file
      ...
```

Notice Layer 2: the big contributors are reported as **files**, not packages —
because this image *compiles Python from source*, so those bytes belong to no
dpkg package. That's the insight: the layer's weight is build artifacts, not an
installed package.

## How it works

1. Load the image tarball / OCI layout via
   [`go-containerregistry`](https://github.com/google/go-containerregistry)
   (handles Docker-save, BuildKit, and containerd/OCI formats) — no daemon.
2. Walk each layer's filesystem diff, recording every added file and its size
   (whiteout/deletion markers are skipped).
3. Build a file→package index from the image's own package databases:
   `/lib/apk/db/installed` (Alpine) and `/var/lib/dpkg/info/*.list` (Debian).
4. For each layer, group the added bytes by owning package; files with no owner
   are reported individually so a large unattributed artifact still surfaces.
5. Map each layer to the Dockerfile instruction that created it
   (`created_by` from the image config) and print a per-layer table.

## Limitations

- **scratch / distroless** images have no package database → layer-blame falls
  back to file-level attribution (still useful, but no package names).
- **Multi-stage `COPY --from`** files are disconnected from their origin
  package, so they show as unattributed in the destination layer.
- v1 supports **apk (Alpine)** and **dpkg (Debian/Ubuntu)** only — rpm and
  language package managers (npm, pip) are not yet handled.

## License

MIT — see [LICENSE](LICENSE).
