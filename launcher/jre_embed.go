//go:build embedjre

package main

import _ "embed"

// jreZip is the trimmed Java runtime, zipped by scripts/build.sh.
//
//go:embed jre.zip
var jreZip []byte
