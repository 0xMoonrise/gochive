# Gochive

Gochive is a personal project to store, back up, and centralize PDF documents, books, and articles. The main goal of this project is to practice and improve my development skills.

## Features

- Upload, search, favorite, edit, and delete files
- PDF viewer (via pdf.js) that downloads only the pages being viewed, so large files open quickly on slow connections
- Thumbnail generation (via pdfium, embedded as WebAssembly)
- Markdown viewer with syntax highlighting, Mermaid diagrams, and MathJax equations
- Pluggable storage backend: local filesystem or S3-compatible storage
- SQLite database, managed with goose migrations
- CLI (built on Cobra) for running the server, backups, thumbnail regeneration, importing files from a URL, and inspecting the active configuration

## Requirements

- SQLite3
- A C compiler (gcc) to build the cgo dependencies: `mattn/go-sqlite3` and `chai2010/webp`

pdfium does not need to be installed. Thumbnails are rendered with the WebAssembly build of pdfium that ships with [go-pdfium](https://github.com/klippa-app/go-pdfium). It is embedded in the `gochive` binary and runs on [wazero](https://wazero.io/), so there is no `libpdfium.so` to install or link against. The module has to be compiled once, which takes a few seconds. `gochive serve` does it in the background at startup, and the result is cached in the user cache directory (`~/.cache/gochive` on Linux) so later runs start much faster. The cache can be deleted at any time.

## Setup

`setup.sh` installs the frontend dependencies that gochive serves at runtime: the Mozilla PDF viewer (pdf.js), highlight.js, Mermaid, MathJax, marked, and DOMPurify. It downloads a pinned version of each and places them under `/opt/gochive/lib`. If a download fails, the installed files are left untouched.

```sh
./setup.sh
```

Run it again at any time to repair the installation. To update a library, change its version at the top of the script and run it again.

The script needs `curl`, `tar`, and `unzip`, and installs them with `dnf` or `apt` if they are missing. It does not install gcc or Go.

## Configuration

Gochive is configured via a TOML file. The configuration file is resolved in the following order. The first candidate found is used.

1. The path set in the `GOCHIVE_CONFIG` environment variable, if present.
2. `/opt/gochive/config.toml`.
3. `./config.toml`, relative to the current working directory.
4. `~/.config/gochive/config.toml`.

If none of these paths resolve to an existing file, startup fails with an explicit error.

A documented `config.example.toml` ships in the repo and inside the Docker image as a reference. Copy it to `config.toml` and adjust it for your setup. Never commit your real `config.toml`. It is excluded via `.gitignore`.

```toml
# Basic configuration
# Storage mode: 1 = filesystem, 2 = s3
mode = 1

# Address and port the server listens on
host = "0.0.0.0"
port = "8080"

# Directory where the SQLite database lives ($DATA/gochive.db)
data = "/opt/gochive/"

# Login for the web interface (HTTP basic auth). Without it, anyone who can
# reach the server can read and delete your files.
# [auth]
# username = "..."
# password = "..."

# Filesystem storage (required if mode = 1)
[fs]
root = "/opt/gochive/"

# S3 storage (required if mode = 2, omit otherwise)
# [s3]
# bucket = "gochive"
# access_key = "..."
# secret_key = "..."
# s3_endpoint = "https://s3.example.com"
# region = "us-east-1"
```

| Field | Description |
|---|---|
| `mode` | Storage backend selector: `1` for local filesystem, `2` for S3-compatible storage. |
| `host` / `port` | Address and port the HTTP server binds to. |
| `data` | Where the SQLite database file lives (`$data/gochive.db`). |
| `auth.username` / `auth.password` | Login for the web interface. Disabled if both are missing. |
| `fs.root` | Where the filesystem storage backend keeps uploaded files (only used when `mode = 1`). |
| `s3.*` | S3-compatible client settings, only used when `mode = 2`. |

> `fs.root` and `data` are separate fields because storage and database location are decoupled by design. In most setups they point to the same path, but they can diverge, for example keeping the database on faster local disk while archived files live elsewhere.

### Authentication

Authentication is disabled by default, and the server logs a warning at startup if it listens on a network address without it. To enable HTTP basic authentication, set `auth.username` and `auth.password` in `config.toml`, or provide them via environment variables, which override the file:

```bash
GOCHIVE_USERNAME=...
GOCHIVE_PASSWORD=...
```

Basic authentication sends the password with every request, so put gochive behind a reverse proxy with HTTPS if you access it from outside a trusted network. Requests that modify data are rejected when they come from another site, so the proxy must forward the original `Host` header.

If you only use gochive from the same machine, you can also set `host = "127.0.0.1"`. With Docker, keep `0.0.0.0` in the config and publish the port with `-p 127.0.0.1:8080:8080` instead.

### S3 secrets

`s3.access_key` and `s3.secret_key` can be set in `config.toml`, but for production deployments it is recommended to keep them out of the file entirely and provide them via environment variables instead, which override the values from the file if present:

```bash
S3_ACCESS_KEY=...
S3_SECRET_KEY=...
```

The scheme of `s3.s3_endpoint` is respected: use `https://` to encrypt the traffic, or `http://` if your storage server does not support TLS.

Keeping the keys in the environment keeps credentials out of any file that persists on disk or gets baked into a container image, and makes rotating a key a matter of updating an env var rather than editing a config file on the server.

Run `gochive status` at any time to print the resolved configuration (mode, paths, and the relevant S3/filesystem settings) without starting the server.

## Running with Docker

Build the image:

```sh
docker build -t gochive:1.0 .
```

The image only ships `config.example.toml` for reference. Your real `config.toml` is never baked into the image and must be mounted at runtime:

```sh
docker run -d --name gochive \
  --mount type=bind,source="$(pwd)/config.example.toml",target=/opt/gochive/config.toml,readonly \
  -v /opt/gochive/:/opt/gochive/ \
# -e S3_ACCESS_KEY=... \
# -e S3_SECRET_KEY=... \
  -p 8080:8080 \
  gochive:1.0
```

(Omit the `S3_*` env vars entirely if you are running in `mode = 1`.)

The container starts the server automatically (`gochive serve`).

## Database

Migrations live in `internal/core/db/migrations` and run against a SQLite file at `$data/gochive.db`.

```sh
make migrate-up      # apply migrations
make migrate-down    # roll back the last migration
make migrate-status  # check current migration status
make db              # open an interactive SQLite shell
```

Query code is generated with sqlc from `internal/database/sqlc.yml`:

```sh
make sqlc
```

## CLI

Everything is handled through a single binary, `gochive` (built on Cobra), which bundles both the HTTP server and the maintenance commands:

```sh
gochive server                  # start the HTTP server on $host:$port
gochive status                  # print the active configuration
gochive backup -p <path>        # back up storage objects and database
gochive restore -p <path>       # restore storage objects and database
gochive generate [id]           # regenerate a thumbnail by id, or all of them if omitted
gochive upload_archive <url>    # download a file from a URL and add it to the archive
gochive version                 # print the binary version
```
