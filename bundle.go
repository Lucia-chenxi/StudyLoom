package main

import "embed"

//go:embed web/*.css web/*.js web/icons.json web/index.html web/book.svg examples/lake.svg examples/摄影入门.zip tools/transcribe.py
var bundle embed.FS
