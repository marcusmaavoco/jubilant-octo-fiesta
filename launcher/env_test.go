package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestBoltEnv(t *testing.T) {
	root := `D:\Games\Bolt (portable)`
	l := newLayout(root)
	j := func(p ...string) string { return filepath.Join(append([]string{root, ".appdata"}, p...)...) }
	base := []string{
		`=C:=C:\Users\me`,
		`Path=C:\Windows\system32;C:\Windows`,
		`AppData=C:\Users\me\AppData\Roaming`,
		`LOCALAPPDATA=C:\Users\me\AppData\Local`,
		`JAVA_HOME=C:\Program Files\Java\jdk-21`,
		`_JAVA_OPTIONS=-Xmx64m`,
		`USERNAME=me`,
	}
	env := boltEnv(l, j("jre"), base)

	got := map[string]string{}
	count := map[string]int{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if k == "" {
			continue
		}
		got[strings.ToUpper(k)] = v
		count[strings.ToUpper(k)]++
	}
	for k, n := range count {
		if n > 1 {
			t.Errorf("%s set %d times", k, n)
		}
	}

	want := map[string]string{
		"APPDATA":           j(),
		"LOCALAPPDATA":      j(),
		"JAVA_HOME":         j("jre"),
		"JAVA_TOOL_OPTIONS": `"-Duser.home=` + j() + `"`,
		"PATH":              j("jre", "bin") + `;C:\Windows\system32;C:\Windows`,
		"USERNAME":          "me",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if _, ok := got["_JAVA_OPTIONS"]; ok {
		t.Error("_JAVA_OPTIONS should be removed")
	}
	if env[0] != `=C:=C:\Users\me` {
		t.Error("per-drive directory entry was dropped")
	}
}
