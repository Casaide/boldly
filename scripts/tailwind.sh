#!/bin/sh
# Builds Boldly's CSS with the Tailwind 4 standalone CLI: no Node, one pinned binary in bin/.
#   scripts/tailwind.sh          build ui/static/boldly.css from ui/styles/boldly.css
#   scripts/tailwind.sh --watch  rebuild Boldly's CSS on every change
set -eu
cd "$(dirname "$0")/.."
version=v4.3.5
case "$(uname -s)-$(uname -m)" in
  Linux-x86_64)  asset=tailwindcss-linux-x64   sum=e47695cee3f0d90623a91f3939b08bdee610eb5ad99340adff9d4145b284d6cc ;;
  Linux-aarch64) asset=tailwindcss-linux-arm64 sum=ffcd0d21dbd7c605dc12743ff0c0b47debc963c86b399674084c1c8f2c96ecad ;;
  Darwin-arm64)  asset=tailwindcss-macos-arm64 sum=f3f4f5d1727e2b693b8f1c9a1492b5dd87008c86ea286bee1589cb458e6235fc ;;
  Darwin-x86_64) asset=tailwindcss-macos-x64   sum=a63702686a3ed048b3135d84a73be49ea9d47f880c9b20e54b3ef60934ad8cdf ;;
  *) echo "tailwind.sh: no Tailwind binary for $(uname -s)-$(uname -m)" >&2; exit 1 ;;
esac
bin=bin/tailwindcss-$version
if [ ! -x "$bin" ]; then
  mkdir -p bin
  curl -fsSL -o "$bin.part" "https://github.com/tailwindlabs/tailwindcss/releases/download/$version/$asset"
  got=$( (sha256sum "$bin.part" 2>/dev/null || shasum -a 256 "$bin.part") | cut -d' ' -f1)
  [ "$got" = "$sum" ] || { rm -f "$bin.part"; echo "tailwind.sh: checksum mismatch for $asset" >&2; exit 1; }
  chmod +x "$bin.part" && mv "$bin.part" "$bin"
fi
ui=ui
if [ "${1:-}" = --watch ]; then
  exec "$bin" -i $ui/styles/boldly.css -o $ui/static/boldly.css --watch
fi
"$bin" -i $ui/styles/boldly.css -o $ui/static/boldly.css 2>/dev/null
