#!/bin/sh
# Downloads what the tests compare with: the fixtures of the release of pele-oracle
# fixtures.toml pins, into testdata/pele/<tag>/, which git ignores. It checks the archive's
# SHA-256. Once the fixtures are there, it does nothing, and the tests run offline.
#
#   ./scripts/fixtures.sh [archive]
#
# Given the path of an archive of fixtures, as pele-oracle's scripts/pack.sh writes one, it
# unpacks that instead of downloading it, still checking its SHA-256. To test fixtures that
# are not packed, set LIMU_FIXTURES to the folder that holds them, as a pele-oracle's out/,
# rather than running this.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
value() { sed -n "s/^$1 *= *\"\(.*\)\"$/\1/p" "$root/fixtures.toml"; }
tag=$(value tag)
sha256=$(value sha256)
dest=$root/testdata/pele/$tag
if [ -d "$dest" ]; then
	exit 0
fi
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
url=https://github.com/firede/pele-oracle/releases/download/$tag/fixtures.tar
if [ $# -gt 0 ]; then
	cp "$1" "$tmp/archive"
else
	echo "fixtures.sh: downloading $url" >&2
	curl -fsSL -o "$tmp/archive" "$url"
fi
# Linux has sha256sum, and macOS has shasum.
if command -v sha256sum >/dev/null 2>&1; then
	got=$(sha256sum "$tmp/archive" | cut -d' ' -f1)
else
	got=$(shasum -a 256 "$tmp/archive" | cut -d' ' -f1)
fi
if [ "$got" != "$sha256" ]; then
	echo "fixtures.sh: the SHA-256 of the archive is $got, not $sha256 as fixtures.toml says" >&2
	exit 1
fi
# The archive is unpacked beside where it goes and moved there whole, so that a folder of the
# tag's name always holds every fixture.
mkdir -p "$tmp/out" "$(dirname "$dest")"
tar -xf "$tmp/archive" -C "$tmp/out"
mv "$tmp/out" "$dest"
echo "fixtures.sh: unpacked into ${dest#"$root"/}" >&2
