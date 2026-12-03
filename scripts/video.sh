#!/bin/sh
# Draws the README demo video (docs/demo.mp4, and docs/demo.gif from it) from fake data: the test writes one
# HTML page per frame plus how long each stays, headless Chrome takes the pictures, ImageMagick cuts away the
# page around them, ffmpeg joins them. Needs Google Chrome, ImageMagick and ffmpeg.
set -e
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
BONAGRAM_VIDEO="$tmp" go test -run TestDemoVideo -count=1 . >/dev/null
chrome="${CHROME:-/Applications/Google Chrome.app/Contents/MacOS/Google Chrome}"
# every frame the same size (the trim can differ by a pixel), padded with the app's background
ls "$tmp"/*.html | xargs -P 6 -I{} sh -c '
	"$0" --headless=new --disable-gpu --hide-scrollbars --force-device-scale-factor=1 \
		--window-size=1400,1100 --screenshot="${1%.html}.raw.png" "file://$1" >/dev/null 2>&1
	magick "${1%.html}.raw.png" -fuzz 2% -trim +repage -background "#121416" -gravity northwest -extent 1050x950 "${1%.html}.png"
' "$chrome" {}
ffmpeg -y -loglevel error -f concat -i "$tmp/frames.txt" -fps_mode cfr -r 30 \
	-c:v libx264 -pix_fmt yuv420p -crf 20 -movflags +faststart docs/demo.mp4
ffmpeg -y -loglevel error -i docs/demo.mp4 -vf \
	"fps=10,scale=840:-1:flags=lanczos,split[a][b];[a]palettegen=max_colors=96:stats_mode=diff[p];[b][p]paletteuse=dither=none:diff_mode=rectangle" \
	docs/demo.gif
rm -rf "$tmp"
ls -l docs/demo.mp4 docs/demo.gif
