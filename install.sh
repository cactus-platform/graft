#!/bin/sh
# Installs Graft as `cactus`, and with it the latest CLI of Cactus:
#
#   curl -fsSL https://raw.githubusercontent.com/cactus-platform/graft/main/install.sh | sh
#
# It goes to ~/.local/bin, or to $CACTUS_INSTALL_DIR.
set -eu

fail() {
  echo "install: $*" >&2
  exit 1
}

# Everything is in a function, so that a script cut short does nothing.
main() {
  from="${GRAFT_RELEASES:-https://github.com/cactus-platform/graft/releases}/latest/download"
  dir="${CACTUS_INSTALL_DIR:-$HOME/.local/bin}"

  os="$(uname -s | tr '[:upper:]' '[:lower:]')" arch="$(uname -m)"
  case "$os" in darwin | linux) ;; *) fail "for $os, see https://github.com/cactus-platform/graft" ;; esac
  case "$arch" in x86_64) arch=amd64 ;; aarch64) arch=arm64 ;; esac

  tmp="$(mktemp -d)"
  next=""
  trap 'rm -rf "$tmp" ${next:+"$next"}' EXIT
  trap 'exit 1' INT TERM

  curl -fsSL -o "$tmp/checksums.txt" "$from/checksums.txt" || fail "could not download $from/checksums.txt"
  line="$(grep "_${os}_${arch}\.tar\.gz\$" "$tmp/checksums.txt")" || fail "there is no build for $os/$arch"
  want="${line%% *}" file="${line##* }"
  echo "downloading $file..."
  curl -fsSL -o "$tmp/$file" "$from/$file" || fail "could not download $from/$file"
  if command -v sha256sum >/dev/null; then sum="$(sha256sum "$tmp/$file")"; else sum="$(shasum -a 256 "$tmp/$file")"; fi
  [ "${sum%% *}" = "$want" ] || fail "$file does not match its checksum: nothing was installed"
  tar -xzf "$tmp/$file" -C "$tmp" cactus

  mkdir -p "$dir"
  next="$dir/.cactus-new-$$" # renamed at the end, so that there is always a whole program
  cp "$tmp/cactus" "$next" && chmod 755 "$next" && mv -f "$next" "$dir/cactus" || fail "cannot write to $dir"
  echo "installed $dir/cactus"
  "$dir/cactus" update </dev/null

  found="$(command -v cactus || true)"
  if [ -z "$found" ]; then
    echo
    echo "$dir is not on your PATH. Add this to the profile of your shell:"
    echo "  export PATH=\"$dir:\$PATH\""
  elif [ "$found" != "$dir/cactus" ]; then
    echo
    echo "note: $found comes first on your PATH: remove it to use the new one" >&2
  fi
}

main
