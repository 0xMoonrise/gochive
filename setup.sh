#!/usr/bin/env bash
#
# Installs the frontend dependencies that gochive serves at runtime: the
# Mozilla PDF viewer (pdf.js) and the JavaScript libraries used by the Markdown
# viewer. It can be run again at any time to repair or update them.
set -euo pipefail

ROOT=/opt/gochive
LIB="${ROOT}/lib"
OWNER=1000:1000

PDFJS_VER="6.1.200"

# npm package | version | directory to copy from the package | destination in lib/
NPM_PACKAGES=(
  "@highlightjs/cdn-assets|11.11.1|.|highlightjs"
  "mermaid|11.16.0|dist|mermaid"
  "mathjax|3.2.2|es5|mathjax"
  "marked|18.0.6|lib|marked"
  "dompurify|3.4.12|dist|dompurify"
)

# Files that gochive loads. Nothing is installed if any of them is missing.
REQUIRED_FILES=(
  pdfjs/build/pdf.mjs
  pdfjs/web/viewer.html
  pdfjs/web/viewer.css
  highlightjs/highlight.min.js
  highlightjs/styles/atom-one-dark.min.css
  mermaid/mermaid.esm.min.mjs
  mathjax/tex-svg.js
  marked/marked.esm.js
  dompurify/purify.es.mjs
)

as_root() {
  if [ "$(id -u)" -eq 0 ]; then
    "$@"
  else
    sudo "$@"
  fi
}

install_tools() {
  local cmd missing=()
  for cmd in curl tar unzip; do
    command -v "$cmd" >/dev/null 2>&1 || missing+=("$cmd")
  done

  if [ "${#missing[@]}" -eq 0 ]; then
    return
  fi

  echo "Installing missing tools: ${missing[*]}"
  if command -v dnf >/dev/null 2>&1; then
    as_root dnf install -y "${missing[@]}"
  elif command -v apt-get >/dev/null 2>&1; then
    as_root apt-get update
    as_root apt-get install -y "${missing[@]}"
  else
    echo "Neither dnf nor apt found. Install manually: ${missing[*]}" >&2
    exit 1
  fi
}

download() {
  curl -fsSL --retry 3 "$1" -o "$2"
}

fetch_pdfjs() {
  echo "Downloading pdf.js@${PDFJS_VER}..."
  download \
    "https://github.com/mozilla/pdf.js/releases/download/v${PDFJS_VER}/pdfjs-${PDFJS_VER}-dist.zip" \
    "${TMP}/pdfjs.zip"
  unzip -q "${TMP}/pdfjs.zip" -d "${STAGE}/pdfjs"
}

fetch_npm() {
  local pkg="$1" ver="$2" subdir="$3" dest="$4"

  echo "Downloading ${pkg}@${ver}..."
  download \
    "https://registry.npmjs.org/${pkg}/-/${pkg##*/}-${ver}.tgz" \
    "${TMP}/${dest}.tgz"
  mkdir -p "${TMP}/${dest}" "${STAGE}/${dest}"
  tar -xzf "${TMP}/${dest}.tgz" -C "${TMP}/${dest}"
  cp -r "${TMP}/${dest}/package/${subdir}/." "${STAGE}/${dest}/"
}

install_tools

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
STAGE="${TMP}/stage"
mkdir "$STAGE"

fetch_pdfjs
for entry in "${NPM_PACKAGES[@]}"; do
  IFS='|' read -r pkg ver subdir dest <<< "$entry"
  fetch_npm "$pkg" "$ver" "$subdir" "$dest"
done

for file in "${REQUIRED_FILES[@]}"; do
  if [ ! -s "${STAGE}/${file}" ]; then
    echo "Missing file after download: ${file}. Nothing was installed." >&2
    exit 1
  fi
done

# Replace each library completely, so no files from older versions are left.
as_root mkdir -p "$LIB"
for dir in "$STAGE"/*/; do
  name=$(basename "$dir")
  as_root rm -rf "${LIB:?}/${name}"
  as_root cp -r "$dir" "${LIB}/${name}"
done
as_root chown -R "$OWNER" "$ROOT"

echo "Frontend dependencies installed in ${LIB}"
