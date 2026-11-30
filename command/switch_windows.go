// Reads the machine-wide Path from the Windows registry, for the warning that a
// Java there beats the switch. javms only reads it. [Claude, 2026-11-30]

package command

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const machineEnvironmentKey = `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`

// machinePathJavaDir returns the first folder on the machine Path with java.exe,
// or "" if there is none or it cannot be read, since this is only a warning. Why
// the registry: the process's PATH mixes in the user's entries. [Claude, 2026-11-30]
func machinePathJavaDir() string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, machineEnvironmentKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer func() { _ = key.Close() }()
	value, _, err := key.GetStringValue("Path")
	if err != nil {
		return ""
	}
	// This process sees the user's JAVA_HOME, which may be the link; the machine
	// Path is expanded with the machine's.
	machineJavaHome, _, _ := key.GetStringValue("JAVA_HOME")
	return firstJavaDir(value, func(entry string) string {
		entry = replaceFold(entry, "%JAVA_HOME%", machineJavaHome)
		expanded, err := registry.ExpandString(entry)
		if err != nil {
			return entry
		}
		return expanded
	}, func(dir string) bool {
		info, err := os.Stat(filepath.Join(dir, "java.exe"))
		return err == nil && !info.IsDir()
	})
}

// replaceFold replaces every occurrence of old, ignoring case, as Windows does
// for variable names. [Claude, 2026-11-30]
func replaceFold(text, old, replacement string) string {
	for i := 0; i+len(old) <= len(text); i++ {
		if strings.EqualFold(text[i:i+len(old)], old) {
			text = text[:i] + replacement + text[i+len(old):]
			i += len(replacement) - 1
		}
	}
	return text
}
