//go:build !windows

// The machine Path exists only on Windows. [Claude, 2026-11-30]

package command

// machinePathJavaDir finds nothing outside Windows. [Claude, 2026-11-30]
func machinePathJavaDir() string { return "" }
