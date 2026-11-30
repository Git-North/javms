// Tests for the rename rule and the merge driver. [Claude, 2026-11-30]
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// If this fails, the rule renames too much or too little. [Claude, 2026-11-30]
func TestRenameText(t *testing.T) {
	for input, want := range map[string]string{
		"javm":                   "javms",
		"javms":                  "javms",
		"run 'javm use 21'":      "run 'javms use 21'",
		`script += "\njavm use"`: `script += "\njavms use"`,
		"JAVM_HOME":              "JAVMS_HOME",
		"JAVA_HOME_BEFORE_JAVM":  "JAVA_HOME_BEFORE_JAVMS",
		"_JAVM_EXECUTABLE ::JAVM:: javm_dispatch": "_JAVMS_EXECUTABLE ::JAVMS:: javms_dispatch",
		`%LOCALAPPDATA%\javm\cmd\javm.cmd`:        `%LOCALAPPDATA%\javms\cmd\javms.cmd`,
		"github.com/felipebz/javm/cfg":            "github.com/felipebz/javm/cfg",
		"https://javm.dev/docs/":                  "https://javm.dev/docs/",
		"shellscripts/javm.sh":                    "shellscripts/javm.sh",
		"jabba openjdk JavmSource":                "jabba openjdk JavmSource",
		"$javmExecutable":                         "$javmsExecutable",
	} {
		if got := renameText(input); got != want {
			t.Errorf("renameText(%q) = %q, want %q", input, got, want)
		}
	}
}

// If this fails, renaming Go source can change code or upstream's comments. [Claude, 2026-11-30]
func TestRenameGo(t *testing.T) {
	input := "package p\n\nimport \"github.com/felipebz/javm/cfg\"\n\n" +
		"// javm reads JAVM_HOME.\nvar javm = \"javm\" + `javm\nJAVM_HOME`\n"
	want := "package p\n\nimport \"github.com/felipebz/javm/cfg\"\n\n" +
		"// javm reads JAVMS_HOME.\nvar javm = \"javms\" + `javms\nJAVMS_HOME`\n"
	if got := string(renameGo([]byte(input))); got != want {
		t.Errorf("renameGo() = %q, want %q", got, want)
	}
}

// If this fails, an upstream merge conflicts on the rename again, or hides a real conflict.
// [Claude, 2026-11-30]
func TestMergeDriver(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	base := "package p\n\nvar a = \"javm one\"\n\nvar b = 1\n\nvar c = \"javm\"\n"
	ours := strings.ReplaceAll(base, "javm", "javms")
	for name, tt := range map[string]struct {
		ours, theirs, want string
		conflict           bool
	}{
		"upstream edits a renamed line": {
			ours:   ours,
			theirs: strings.Replace(base, "javm one", "javm two", 1),
			want:   strings.Replace(ours, "javms one", "javms two", 1),
		},
		"both change the same line": {
			ours:     strings.Replace(ours, "javms one", "fork", 1),
			theirs:   strings.Replace(base, "javm one", "upstream", 1),
			conflict: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			paths := make([]string, 3)
			for i, content := range []string{base, tt.ours, tt.theirs} {
				paths[i] = filepath.Join(dir, []string{"base", "ours", "theirs"}[i])
				if err := os.WriteFile(paths[i], []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			status, err := mergeDriver(paths[0], paths[1], paths[2], "command/x.go")
			if err != nil {
				t.Fatal(err)
			}
			if (status != 0) != tt.conflict {
				t.Fatalf("status = %d, want conflict %v", status, tt.conflict)
			}
			if tt.conflict {
				return
			}
			got, err := os.ReadFile(paths[1])
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("merged = %q, want %q", got, tt.want)
			}
		})
	}
}
