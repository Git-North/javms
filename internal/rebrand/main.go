// Command rebrand applies the fork's javm -> javms rename. It is one repeatable rule instead of
// hand edits, so that upstream merges can be renamed the same way before git compares them (see FORK.md).
// [Claude, 2026-11-30]
//
// Usage, from the repository root:
//
//	go run ./internal/rebrand                      rename every covered file in place
//	rebrand -merge <base> <ours> <theirs> <path>   git merge driver
package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// renameText adds the "s" to every standalone "javm" and "JAVM" in text.
// Letters on either side mean another word (javms, JavmSource), which also makes a second run a no-op.
// [Claude, 2026-11-30]
func renameText(text string) string {
	var out strings.Builder
	done := 0
	for i := 0; i+4 <= len(text); i++ {
		word := text[i : i+4]
		if (word != "javm" && word != "JAVM") || !startsWord(text, i) ||
			continuesWord(text[i+4:]) || isUpstreamReference(text, i) {
			continue
		}
		out.WriteString(text[done : i+4])
		if word == "JAVM" {
			out.WriteByte('S')
		} else {
			out.WriteByte('s')
		}
		done = i + 4
	}
	out.WriteString(text[done:])
	return out.String()
}

// continuesWord reports whether the letters after the word make it another one. The PowerShell
// wrapper's variable is the exception, renamed like its siblings in the other shells. [Claude, 2026-11-30]
func continuesWord(after string) bool {
	return after != "" && isLetter(after[0]) && !strings.HasPrefix(after, "Executable")
}

// startsWord reports whether no letter precedes text[i]. The n, r or t of an escape such as "\njavm"
// does not count, because the text is Go source, not the string's value. [Claude, 2026-11-30]
func startsWord(text string, i int) bool {
	if i == 0 || !isLetter(text[i-1]) {
		return true
	}
	return i >= 2 && text[i-2] == '\\' && strings.IndexByte("nrt", text[i-1]) >= 0
}

func isLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// isUpstreamReference reports whether the word at i names upstream and must stay: its repository and
// Go module path, its website, or the embedded script files whose names the fork keeps.
// [Claude, 2026-11-30]
func isUpstreamReference(text string, i int) bool {
	before, after := text[:i], text[i+4:]
	return strings.HasSuffix(before, "felipebz/") || strings.HasSuffix(before, "shellscripts/") ||
		strings.HasPrefix(after, ".dev")
}

// renameGo renames inside string literals only. Comments keep upstream's wording to keep merges small,
// except for JAVM_* variable names, which would otherwise name variables that no longer exist.
// Identifiers never change. [Claude, 2026-11-30]
func renameGo(src []byte) []byte {
	var s scanner.Scanner
	fileSet := token.NewFileSet()
	file := fileSet.AddFile("", fileSet.Base(), len(src))
	// Scan errors are ignored: a file with conflict markers must still pass through.
	s.Init(file, src, nil, scanner.ScanComments)

	var out bytes.Buffer
	done := 0
	for {
		pos, tok, literal := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok != token.STRING && tok != token.COMMENT {
			continue
		}
		start := file.Offset(pos)
		// The scanner drops carriage returns from some literals, so slice the source by what it read.
		end := start + len(literal)
		if end > len(src) || string(src[start:end]) != literal {
			continue
		}
		renamed := renameText(literal)
		if tok == token.COMMENT {
			renamed = renameVariables(literal)
		}
		out.Write(src[done:start])
		out.WriteString(renamed)
		done = end
	}
	out.Write(src[done:])
	return out.Bytes()
}

// renameVariables renames only the upper-case form, as used by environment variables.
// [Claude, 2026-11-30]
func renameVariables(comment string) string {
	parts := strings.Split(comment, "JAVM")
	for i := 1; i < len(parts); i++ {
		if parts[i] == "" || !isLetter(parts[i][0]) {
			parts[i] = "S" + parts[i]
		}
	}
	return strings.Join(parts, "JAVM")
}

// renamerFor returns how to rename the file at a slash-separated repository path, or nil if the rule
// does not cover it. Prose files are left out: there "javm" often means upstream. [Claude, 2026-11-30]
func renamerFor(path string) func([]byte) []byte {
	switch {
	case strings.HasPrefix(path, "internal/rebrand/"), strings.HasPrefix(path, "rust/"):
		return nil
	case strings.HasSuffix(path, ".go"):
		return renameGo
	case strings.HasPrefix(path, "command/shellscripts/"), path == "install.sh", path == "install.ps1":
		return func(src []byte) []byte { return []byte(renameText(string(src))) }
	}
	return nil
}

// walk calls visit for every covered file under root with its current and renamed content.
// Shared by the in-place run and the guard test, so both cover the same files. [Claude, 2026-11-30]
func walk(root string, visit func(path string, src, renamed []byte) error) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rename := renamerFor(filepath.ToSlash(relative))
		if rename == nil || !entry.Type().IsRegular() {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return visit(path, src, rename(src))
	})
}

// mergeDriver renames the three versions of a file and then merges them as git would. Renaming base
// and theirs too means the fork's rename never shows up as a change that could conflict.
// It returns git's exit status: 0 for a clean merge, otherwise conflicts or failure.
// [Claude, 2026-11-30]
func mergeDriver(base, ours, theirs, path string) (int, error) {
	if rename := renamerFor(path); rename != nil {
		for _, name := range []string{base, ours, theirs} {
			src, err := os.ReadFile(name)
			if err != nil {
				return 0, err
			}
			if err := os.WriteFile(name, rename(src), 0o600); err != nil {
				return 0, err
			}
		}
	}
	merge := exec.Command("git", "merge-file", "-L", "ours", "-L", "base", "-L", "theirs", ours, base, theirs)
	merge.Stderr = os.Stderr
	err := merge.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, err
}

// run dispatches the two modes and returns the exit status. [Claude, 2026-11-30]
func run(args []string) (int, error) {
	if len(args) == 5 && args[0] == "-merge" {
		return mergeDriver(args[1], args[2], args[3], args[4])
	}
	if len(args) != 0 {
		return 0, errors.New("usage: rebrand [-merge <base> <ours> <theirs> <path>]")
	}
	// Refuses to rewrite whatever else a wrong working directory holds.
	if _, err := os.Stat("internal/rebrand/main.go"); err != nil {
		return 0, errors.New("run rebrand from the repository root")
	}
	return 0, walk(".", func(path string, src, renamed []byte) error {
		if bytes.Equal(src, renamed) {
			return nil
		}
		fmt.Println(path)
		return os.WriteFile(path, renamed, 0o644)
	})
}

func main() {
	status, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "rebrand:", err)
		// git reads a status above 128 as a failed driver rather than a conflict.
		os.Exit(129)
	}
	os.Exit(status)
}
