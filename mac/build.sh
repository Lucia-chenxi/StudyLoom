#!/bin/bash
set -euo pipefail
if [ "$#" -lt 1 ]; then echo "用法  mac/build.sh 输出目录" >&2; exit 1; fi
mkdir -p "$1"
dest="$(cd "$1" && pwd)"
cd "$(dirname "$0")/.."
app="$dest/学习工坊.app"
if [ -e "$app" ]; then
  echo "目标已存在，请指定空的输出目录。" >&2
  exit 1
fi
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
cp mac/Info.plist "$app/Contents/"
cp mac/StudyLoom.icns "$app/Contents/Resources/"
flags=(-O -swift-version 5 -target arm64-apple-macosx13.0)
if [ "$#" -eq 2 ]; then
  flags+=(-D TESTING)
  cp "$2" "$app/Contents/Resources/integration.js"
  /usr/bin/plutil -replace CFBundleIdentifier -string local.studyloom.integration "$app/Contents/Info.plist"
fi
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$app/Contents/MacOS/loom-engine" .
swiftc "${flags[@]}" mac/main.swift -o "$app/Contents/MacOS/StudyLoom"
test ! "$app/Contents/MacOS/loom-engine" -ef "$app/Contents/MacOS/StudyLoom"
"$app/Contents/MacOS/loom-engine" help | grep -q "studyloom list"
codesign --force --sign - --timestamp=none "$app/Contents/MacOS/loom-engine"
codesign --force --sign - --timestamp=none "$app"
codesign --verify --deep --strict "$app"
