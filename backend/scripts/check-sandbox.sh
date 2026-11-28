#!/bin/sh
# Run inside the same image and candidate Pod security context as the backend.
set -eu

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM
secret=$(mktemp)
trap 'rm -rf "$work"; rm -f "$secret"' EXIT HUP INT TERM
printf 'outside-the-sandbox\n' > "$secret"
printf 'fn main() { println!("sandbox-ok"); }\n' > "$work/main.rs"

sysroot=$(rustc --print sysroot)
run_bwrap() {
  set -- --die-with-parent --new-session --unshare-all --clearenv \
    --setenv PATH /usr/bin:/bin --setenv TMPDIR /work \
    --ro-bind "$sysroot" /toolchain --dev /dev --proc /proc \
    --tmpfs /tmp --bind "$work" /work --chdir /work
  for path in /usr /lib /lib64 /bin; do
    if [ -e "$path" ]; then
      set -- "$@" --ro-bind "$path" "$path"
    fi
  done
  bwrap "$@" -- /toolchain/bin/rustc --sysroot /toolchain \
    --edition=2021 --target=wasm32-wasip1 -o /work/main.wasm /work/main.rs
}

echo 'Checking Bubblewrap namespace creation and Rust compilation'
run_bwrap
test "$(wasmtime run -W max-memory-size=10485760,timeout=5s "$work/main.wasm")" = sandbox-ok

# include_str! reads during compilation. A private file outside /work must be hidden.
printf 'const LEAK: &str = include_str!("%s"); fn main() { println!("{}", LEAK); }\n' "$secret" > "$work/main.rs"
if run_bwrap >"$work/denied.log" 2>&1; then
  echo 'FAIL: compiler read a file outside its sandbox' >&2
  exit 1
fi
if ! grep -q 'couldn.t read' "$work/denied.log"; then
  cat "$work/denied.log" >&2
  echo 'FAIL: expected a Rust file-access error, not a sandbox setup error' >&2
  exit 1
fi
echo 'PASS: Bubblewrap compiled WASM and hid a private file'
