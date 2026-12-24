#!/bin/sh
# Makes helper.tar.gz, what the editor puts on a server to complete Python:
# helper.py, and the Jedi and Parso it uses, from PyPI, without the parts for
# Python 2 and Django.
set -eu
cd "$(dirname "$0")"
w=$(mktemp -d)
trap 'rm -rf "$w"' EXIT
pip download -q --no-deps -d "$w" --require-hashes -r /dev/stdin <<'R'
jedi==0.19.2 --hash=sha256:a8ef22bde8490f57fe5c7681a3c83cb58874daf72b4784de3cce5b6ef6edb5b9
parso==0.8.5 --hash=sha256:646204b5ee239c396d040b90f9e272e9a8017c630092bf59980beb62fd033887
R
mkdir "$w/d"
for f in "$w"/*.whl; do unzip -q "$f" -d "$w/d"; done
cp "$w"/d/jedi-*.dist-info/LICENSE.txt "$w/d/jedi/LICENSE.txt"
cp "$w"/d/parso-*.dist-info/LICENSE.txt "$w/d/parso/LICENSE.txt" 2>/dev/null ||
  cp "$w"/d/parso-*.dist-info/licenses/LICENSE.txt "$w/d/parso/LICENSE.txt"
rm -rf "$w"/d/*.dist-info "$w/d/jedi/third_party/django-stubs"
rm -rf "$w/d/jedi/third_party/typeshed/stdlib/2" "$w/d/jedi/third_party/typeshed/third_party/2"
mkdir "$w/d/jedi/third_party/typeshed/stdlib/2" "$w/d/jedi/third_party/typeshed/third_party/2"
cp helper.py "$w/d/"
tar -C "$w/d" --sort=name --owner=0 --group=0 --numeric-owner --mtime='2026-01-01 00:00Z' -cf - . | gzip -9n > helper.tar.gz
ls -l helper.tar.gz
