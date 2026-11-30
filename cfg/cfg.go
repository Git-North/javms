package cfg

import (
	"os"
	"path/filepath"
	"runtime"
)

func Dir() string {
	home := os.Getenv("JAVMS_HOME")
	if home != "" {
		return filepath.Clean(home)
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		// Fallback to a temporary directory to avoid exiting the process from library code
		homeDir = os.TempDir()
	}

	switch runtime.GOOS {
	case "windows":
		// Windows: %LOCALAPPDATA%\javms\jdks
		localAppData := os.Getenv("LOCALAPPDATA")
		return filepath.Join(localAppData, "javms")
	case "darwin":
		// macOS: ~/Library/Application Support/javms/jdks
		return filepath.Join(homeDir, "Library", "Application Support", "javms")
	default:
		// Linux and others: ~/.local/share/javms/jdks
		xdgDataHome := os.Getenv("XDG_DATA_HOME")
		if xdgDataHome == "" {
			// Default according to XDG spec
			xdgDataHome = filepath.Join(homeDir, ".local", "share")
		}
		return filepath.Join(xdgDataHome, "javms")
	}
}
