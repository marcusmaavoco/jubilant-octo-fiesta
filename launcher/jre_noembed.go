//go:build !embedjre

package main

// Built without -tags embedjre: no Java runtime inside, jre\ must already
// exist next to the .exe.
var jreZip []byte
