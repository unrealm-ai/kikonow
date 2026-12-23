#!/bin/sh
set -eu
arch=$1
case "$arch" in
  amd64|arm64) ;;
  *) echo "Unsupported sandbox architecture: $arch" >&2; exit 1 ;;
esac

mkdir -p /out
sed "s/{arch}/$arch/g" cli-artifacts.txt > archives
while read -r source member amd64 arm64; do
  case "$source" in ''|'#'*) continue ;; esac
  sha=$amd64
  if [ "$arch" = arm64 ]; then sha=$arm64; fi
  target="/out/${member##*/}"
  test ! -e "$target"
  curl --proto '=https' --proto-redir '=https' -fsSL --retry 3 "https://github.com/$source" -o archive.tar.gz
  echo "$sha  archive.tar.gz" | sha256sum -c -
  tar -xzf archive.tar.gz -- "$member"
  install -m 0755 "$member" "$target"
done < archives
