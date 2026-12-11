#!/usr/bin/env bash
# Builds the s3270 and pr3287 that 3270Web carries, from the x3270 source.
#
# To move to another release: change the two values below, run this on Ubuntu
# 24.04 (WSL will do), then run `go generate ./internal/assets` and update the
# version in THIRD-PARTY-LICENSES.md.
#
#   sudo apt-get install build-essential libssl-dev mingw-w64 python3 curl
set -euo pipefail

version=4.5ga6
sha256=06faf5ce883852258cc6a2a4da9fe5ce023e97d01e50625ff36f4a01ea703468

out="$(cd "$(dirname "$0")/../s3270-bin" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
cd "$work"

curl -fsSL -o src.tgz "https://x3270.bgp.nu/download/04.05/suite3270-$version-src.tgz"
echo "$sha256  src.tgz" | sha256sum -c -
mkdir linux windows
tar xzf src.tgz -C linux --strip-components=1
tar xzf src.tgz -C windows --strip-components=1

# The build puts the name of whoever ran it in the version string.
unset USER USERNAME LOGNAME

only="--enable-s3270 --disable-x3270 --disable-c3270 --disable-b3270 --disable-tcl3270 --disable-playback --disable-mitm --disable-wc3270"
(cd linux && ./configure $only --disable-pr3287 && make -j"$(nproc)")
(cd windows && ./configure --host=i686-w64-mingw32 $only --enable-pr3287 && make -j"$(nproc)")

strip -o "$out/s3270-linux-amd64" "$(find linux/obj -name s3270 -type f -path '*/s3270/s3270')"
built=windows/obj/i686-w64-mingw32
i686-w64-mingw32-strip -o "$out/s3270.exe" "$built/s3270/s3270.exe"
i686-w64-mingw32-strip -o "$out/pr3287.exe" "$built/pr3287/pr3287.exe"
ls -l "$out"
