#!/bin/sh
# make-overlay.sh <outdir> [--apply]: makes a patched copy of modernc.org/libc, the C library under the pure Go SQLite, in <outdir>/libc, and <outdir>/alt.mod and alt.sum that replace it.
# Build the phone core with GOFLAGS=-modfile=<outdir>/alt.mod, or, for gomobile (which reads go.mod itself), run with --apply in a throwaway checkout: it adds the replace to go.mod. The patch sends the legacy system calls Android's x86_64 seccomp filter kills an app for through their "at" form
# (libc_android_amd64_remap.go); it changes nothing on arm64 and arm, and nothing in the module cache or in go.mod.
set -eu
OUT=$(mkdir -p "$1" && cd "$1" && pwd)
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)
LIBC=$(cd "$ROOT" && go list -m -f '{{.Dir}}' modernc.org/libc)
rm -rf "$OUT/libc"; cp -r "$LIBC" "$OUT/libc"; chmod -R u+w "$OUT/libc"
sed -i -e 's/unix\.Syscall6(uintptr(n),/androidSyscall6(uintptr(n),/g; s/unix\.Syscall(uintptr(n),/androidSyscall(uintptr(n),/g' "$OUT/libc/syscall_musl.go"
cp "$HERE/libc_android_amd64_remap.go" "$HERE/libc_android_amd64_other.go" "$OUT/libc/"
cp "$ROOT/go.mod" "$OUT/alt.mod"; cp "$ROOT/go.sum" "$OUT/alt.sum"
printf '\nreplace modernc.org/libc => %s\n' "$OUT/libc" >> "$OUT/alt.mod"
[ "${2:-}" = --apply ] && printf '\nreplace modernc.org/libc => %s\n' "$OUT/libc" >> "$ROOT/go.mod"
echo "$OUT/alt.mod"
