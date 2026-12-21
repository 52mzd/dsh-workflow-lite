#!/bin/sh
# Regenerate the PNGs for the in-app mark and non-Apple bundles using Xcode 26+.
set -eu
cd "$(dirname "$0")"
output="$(mktemp -d)"
trap 'rm -rf "$output"' EXIT
for variant in light dark; do
  dir="$output/$variant"
  mkdir -p "$dir"
  cp -R AppIcon.icon "$dir/"
  suffix=""
  if [ "$variant" = dark ]; then
    suffix="-dark"
    # The compatibility ICNS uses the default fills. Select the dark
    # specializations in this temporary copy to export the matching variant.
    node - "$dir/AppIcon.icon/icon.json" <<'JS'
const fs = require('node:fs')
const file = process.argv[2]
const icon = JSON.parse(fs.readFileSync(file, 'utf8'))
for (const item of [icon, ...icon.groups.flatMap(g => g.layers)]) {
  const dark = item['fill-specializations']?.find(f => f.appearance === 'dark')
  if (dark) item['fill-specializations'] = [{ value: dark.value }]
}
fs.writeFileSync(file, JSON.stringify(icon))
JS
  fi
  xcrun actool "$dir/AppIcon.icon" --compile "$dir" --app-icon AppIcon \
    --platform macosx --target-device mac --minimum-deployment-target 13.0 \
    --output-partial-info-plist "$dir/icons.plist"
  iconutil --convert iconset "$dir/AppIcon.icns" -o "$dir/AppIcon.iconset"
  cp "$dir/AppIcon.iconset/icon_128x128@2x.png" "../internal/launcher/emblem$suffix.png"
done
