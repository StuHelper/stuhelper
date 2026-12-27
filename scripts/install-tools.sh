#!/bin/sh
set -eu

bin=${STUHELPER_TOOLS_DIR:-"$HOME/.cache/stuhelper-tools"}/bin
case "$(uname -s)/$(uname -m)" in
  Linux/x86_64) arch=amd64 ;;
  Linux/aarch64|Linux/arm64) arch=arm64 ;;
  *) echo "Supported platforms: linux/amd64, linux/arm64" >&2; exit 1 ;;
esac
mkdir -p "$bin"
tmp=$(mktemp -d "$bin/.install.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM

verify() {
  printf '%s  %s\n' "$1" "$2" | sha256sum --check --status
}

install_tool() {
  tool=$1
  member=$tool
  case "$tool" in
    cbindgen)
      archive=cbindgen-ubuntu22.04
      case "$arch" in
        amd64) binary=27ac237e2ad3ffaffc8ecce0c03e3caa1d1b09e691906c3cb0967367ff6d783d ;;
        arm64) archive=$archive-aarch64; binary=1838dfc7ddfb7e941556505fa6eebc5c28553eb03118980262c760594e240bdb ;;
      esac
      version=0.29.4
      if [ ! -x "$bin/$tool" ] || ! verify "$binary" "$bin/$tool"; then
        curl -fsSL --retry 3 "https://github.com/mozilla/cbindgen/releases/download/$version/$archive" -o "$tmp/$tool"
        verify "$binary" "$tmp/$tool" || { echo "SHA256 mismatch: $tool" >&2; exit 1; }
        chmod 755 "$tmp/$tool"
        mv -f "$tmp/$tool" "$bin/$tool"
      fi
      echo "Verified $bin/$tool v$version ($arch)"
      return ;;
    sqlc) repo=sqlc-dev/sqlc; version=1.31.1 ;;
    actionlint) repo=rhysd/actionlint; version=1.7.12 ;;
    golangci-lint) repo=golangci/golangci-lint; version=2.16.0 ;;
    gitleaks) repo=gitleaks/gitleaks; version=8.30.1 ;;
    *) echo "Usage: $0 [all | cbindgen | sqlc | actionlint | golangci-lint | gitleaks] ..." >&2; exit 2 ;;
  esac
  archive=${tool}_${version}_linux_${arch}.tar.gz
  if [ "$tool" = golangci-lint ]; then
    archive=$tool-$version-linux-$arch.tar.gz
    member=${archive%.tar.gz}/$tool
  elif [ "$tool" = gitleaks ] && [ "$arch" = amd64 ]; then
    archive=gitleaks_${version}_linux_x64.tar.gz
  fi

  # GitHub release asset SHA256 and the SHA256 of its executable, respectively.
  # Check the executable directly on cache hits, without trusting cache metadata.
  case "$archive" in
    actionlint_1.7.12_linux_amd64.tar.gz)
      asset=8aca8db96f1b94770f1b0d72b6dddcb1ebb8123cb3712530b08cc387b349a3d8
      binary=c872d6db8c6bf83a8eaa704fc93999f027d55dffbc63b8a6abdccb47df5f4cd4 ;;
    actionlint_1.7.12_linux_arm64.tar.gz)
      asset=325e971b6ba9bfa504672e29be93c24981eeb1c07576d730e9f7c8805afff0c6
      binary=ac0323433c2853ec3fb978c611430c5b3dc5d43c58d1a1ec031b00ab572beb60 ;;
    gitleaks_8.30.1_linux_x64.tar.gz)
      asset=551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb
      binary=88f91962aa2f93ac6ab281d553b9e125f5197bbbce38f9f2437f7299c32e5509 ;;
    gitleaks_8.30.1_linux_arm64.tar.gz)
      asset=e4a487ee7ccd7d3a7f7ec08657610aa3606637dab924210b3aee62570fb4b080
      binary=00e91bbe655bd7c47753e8cfe61cb76ea1a5d7e7702fe161ee40102b46b3823b ;;
    golangci-lint-2.16.0-linux-amd64.tar.gz)
      asset=9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758
      binary=604edcaed6c6bcd19557b8d438852be9193526e82aec13bcc27307db7f101aaa ;;
    golangci-lint-2.16.0-linux-arm64.tar.gz)
      asset=528fd13315d32c624407cbd1f8e0193cbb469c3911ff5c998fbc5a40091e1066
      binary=9200b1d90cbad0d253cb16afb5496e531e6fcbfc22cc32c107d99a6e1142f14d ;;
    sqlc_1.31.1_linux_amd64.tar.gz)
      asset=497ae4fcdfa64c5b0c311ffe4c2bd991e43991e82e5367792ed78bc2dca27354
      binary=0496fbc18f603e2fbd10c752942d1389a1fa9bc3d18de7243ec00cccd611575f ;;
    sqlc_1.31.1_linux_arm64.tar.gz)
      asset=b7cae247740d0c51a1e657479e5b2d21e6fef428f596682a01bc55bf4ab8a23d
      binary=3b42bdbc5be1d534b95fc6b9f0e1572e6aa555fda3c96f208cb26abb1bb77d7e ;;
    *) echo "Missing SHA256 for $archive" >&2; exit 1 ;;
  esac
  if [ ! -x "$bin/$tool" ] || ! verify "$binary" "$bin/$tool"; then
    curl -fsSL --retry 3 "https://github.com/$repo/releases/download/v$version/$archive" -o "$tmp/$archive"
    verify "$asset" "$tmp/$archive" || { echo "SHA256 mismatch: $archive" >&2; exit 1; }
    tar -xOzf "$tmp/$archive" "$member" > "$tmp/$tool"
    verify "$binary" "$tmp/$tool" || { echo "SHA256 mismatch: $tool" >&2; exit 1; }
    chmod 755 "$tmp/$tool"
    mv -f "$tmp/$tool" "$bin/$tool"
  fi
  echo "Verified $bin/$tool v$version ($arch)"
}

if [ "$#" -eq 0 ] || [ "$*" = all ]; then set -- cbindgen sqlc actionlint golangci-lint gitleaks; fi
for name do install_tool "$name"; done
