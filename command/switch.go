// The `javms switch` command: one stable link that holds the active JDK, and what
// the rest of javms needs in order to stay correct around it. It is the fork's own
// file, so that merging upstream does not conflict with it. The link itself is made
// by the javms-link helper (rust/javms-link). [Claude, 2026-11-30]

package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/felipebz/javm/cfg"
	"github.com/spf13/cobra"
)

const (
	// switchLinkName is the link's name in the data folder. Why: not jdk/default,
	// which upstream manages, and outside jdk/, which is scanned for JDKs.
	// [Claude, 2026-11-30]
	switchLinkName = "current"
	linkHelperName = "javms-link"
	// linkHelperSchema is the JSON version of javms-link that this code reads.
	linkHelperSchema = 1
	// linkHelperTimeout only guards against a hung helper; a switch takes
	// milliseconds, plus a few seconds when Windows announces the new environment.
	linkHelperTimeout = time.Minute
)

// switchExecutable, runLinkHelper and machineJavaDir are variables so that tests
// can stand in for the running binary, the helper and the Windows registry.
// [Claude, 2026-11-30]
var (
	switchExecutable = os.Executable
	runLinkHelper    = execLinkHelper
	machineJavaDir   = machinePathJavaDir
)

// NewSwitchCommand creates `javms switch`. Why: --show and --off are flags rather
// than subcommands, so that no word can be mistaken for a selector or an alias.
// [Claude, 2026-11-30]
func NewSwitchCommand() *cobra.Command {
	var show, off bool
	cmd := &cobra.Command{
		Use:   "switch [selector]",
		Short: "Switch every shell to a JDK",
		Long: "Point the switch link, JAVMS_HOME/current, at a JDK. Every shell whose JAVA_HOME is the link follows,\n" +
			"including shells that are already open, and the choice survives a restart. Without a selector, the\n" +
			"selector is read from the nearest .java-version. On macOS and Linux, shells use the link when their\n" +
			"profile runs 'javms init <shell>' and they start after the first switch. On Windows, switch also sets\n" +
			"the user's JAVA_HOME and Path. 'javms use' still overrides the JDK of a single shell.",
		Args: UsageArgs(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case show && off:
				return UsageError(errors.New("--show and --off cannot be combined"))
			case (show || off) && len(args) != 0:
				return UsageError(errors.New("--show and --off take no selector"))
			case show:
				return showSwitch(cmd)
			case off:
				return switchOff(cmd)
			}
			var selector string
			if len(args) == 1 {
				selector = args[0]
			} else {
				fromFile, err := javaVersionSelector()
				if err != nil {
					return UsageError(err)
				}
				selector = fromFile
			}
			return switchTo(cmd, selector)
		},
		Example: "  javms switch 21\n" +
			"  javms switch        # the JDK named in .java-version\n" +
			"  javms switch --show\n" +
			"  javms switch --off",
	}
	cmd.Flags().BoolVar(&show, "show", false, "print the JDK that is switched on")
	cmd.Flags().BoolVar(&off, "off", false, "remove the switch link (and the user variables on Windows)")
	return cmd
}

// switchTo resolves selector as `use` does and points the link at that JDK's Java
// home. Why the home and not the selector: the link is all that shells read.
// [Claude, 2026-11-30]
func switchTo(cmd *cobra.Command, selector string) error {
	ctx := cmd.Context()
	jdk, err := resolveJDKContext(ctx, selector)
	if err != nil {
		return err
	}
	selected, err := buildJDKEnvironment(jdk.Path, nil)
	if err != nil {
		return err
	}
	link, err := switchLinkPath()
	if err != nil {
		return err
	}
	if _, err := callLinkHelper(ctx, "set", "--link", link, "--target", selected.JavaHome); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Switched to %s (%s)\n",
		sanitizeTerminalText(jdk.Identifier), sanitizeTerminalText(selected.JavaHome)); err != nil {
		return fmt.Errorf("write switch confirmation: %w", err)
	}
	if hostGOOS == "windows" {
		return setWindowsEnvironment(ctx, link)
	}
	explainShellState(ctx, link, os.Environ())
	return nil
}

// setWindowsEnvironment makes new consoles use the link, then says what the user
// still has to do or know. Why after set: the helper's contract asks for it, so
// that JAVA_HOME never names a link that could not be made. [Claude, 2026-11-30]
func setWindowsEnvironment(ctx context.Context, link string) error {
	response, err := callLinkHelper(ctx, "env", "set", "--link", link)
	if err != nil {
		return fmt.Errorf("the JDK is switched, but the user environment was not updated; run the command again: %w", err)
	}
	logger := loggerFromContext(ctx)
	if previous := response.PreviousJavaHome; response.JavaHomeChanged && previous != nil && !samePath(*previous, link) {
		logger.Infof("The user variable JAVA_HOME was %s; 'javms switch --off' does not bring it back",
			sanitizeTerminalText(*previous))
	}
	env := os.Environ()
	switch {
	case hasUseOverride(env):
		explainUseOverride(ctx, link, env)
		if response.Changed {
			logger.Info("Open a new console to use the switched JDK elsewhere; consoles opened from now on follow later switches")
		}
	case response.Changed || !shellFollows(link, env):
		logger.Info("Open a new console to use the switched JDK; consoles opened from now on follow later switches")
	}
	if dir := machineJavaDir(); dir != "" {
		warnOnce(ctx, fmt.Errorf("the machine Path has a Java in %s, which Windows puts before the user Path, so plain 'java' keeps "+
			"running it; remove that entry (needs admin rights), or run it as %%JAVA_HOME%%\\bin\\java", sanitizeTerminalText(dir)))
	}
	return nil
}

// shellFollows reports whether this shell's JAVA_HOME is the link itself.
// [Claude, 2026-11-30]
func shellFollows(link string, env []string) bool {
	home, ok := lookupEnvironmentValue(env, "JAVA_HOME")
	return ok && samePath(home, link)
}

// hasUseOverride reports whether `javms use` is active in this shell. [Claude, 2026-11-30]
func hasUseOverride(env []string) bool {
	_, active := activeJavaHome(env)
	return active
}

// explainUseOverride says how a shell under `javms use` gets back to the switch.
// Why two texts: deactivate restores the JAVA_HOME from before use, which is the
// link only if the shell was on the link then. [Claude, 2026-11-30]
func explainUseOverride(ctx context.Context, link string, env []string) {
	if before, ok := lookupEnvironmentValue(env, javaHomeBeforeJavmKey); ok && samePath(before, link) {
		loggerFromContext(ctx).Info("This shell keeps the JDK from 'javms use'; run 'javms deactivate' to follow the switch")
		return
	}
	loggerFromContext(ctx).Info("This shell keeps the JDK from 'javms use'; open a new shell to follow the switch")
}

// explainShellState tells a macOS or Linux user when the switch does not reach
// the shell it was typed in. Why: the command succeeds either way, and `java`
// would silently stay the old one. [Claude, 2026-11-30]
func explainShellState(ctx context.Context, link string, env []string) {
	switch {
	case hasUseOverride(env):
		explainUseOverride(ctx, link, env)
	case !shellFollows(link, env):
		setup := "runs 'javms init <shell>'"
		if hint, ok := detectedShellHint(); ok {
			setup = "has:\n" + hint.command
		}
		loggerFromContext(ctx).Infof("This shell does not follow the switch. Open a new shell whose profile %s", setup)
	}
}

// showSwitch prints the identifier of the switched-on JDK, as `current` does for
// one shell, or the home when no known JDK has it. [Claude, 2026-11-30]
func showSwitch(cmd *cobra.Command) error {
	link, err := switchLinkPath()
	if err != nil {
		return err
	}
	response, err := callLinkHelper(cmd.Context(), "show", "--link", link)
	if errors.Is(err, ErrNotFound) {
		return NotFoundError(errors.New("no JDK is switched on; run 'javms switch <selector>'"))
	}
	if err != nil {
		return err
	}
	if !response.HasJava {
		return NotFoundError(fmt.Errorf("the switched-on JDK is gone: %s points at %s; run 'javms switch <selector>' or 'javms switch --off'",
			sanitizeTerminalText(link), sanitizeTerminalText(response.Target)))
	}
	jdks, err := LsContext(cmd.Context(), false)
	if err != nil {
		return err
	}
	name := response.Target
	if jdk, ok := jdkWithHome(jdks, response.Target); ok {
		name = jdk.Identifier
	}
	if _, err := fmt.Fprintln(cmd.OutOrStdout(), sanitizeTerminalText(name)); err != nil {
		return fmt.Errorf("write switched version: %w", err)
	}
	return nil
}

// switchOff removes the link and, on Windows, the user variables. Why this order:
// if something that is not a link is at the path, the helper refuses and nothing
// has changed yet. [Claude, 2026-11-30]
func switchOff(cmd *cobra.Command) error {
	ctx := cmd.Context()
	link, err := switchLinkPath()
	if err != nil {
		return err
	}
	removed, err := callLinkHelper(ctx, "remove", "--link", link)
	if err != nil {
		return err
	}
	changed := removed.Changed
	if hostGOOS == "windows" {
		environment, err := callLinkHelper(ctx, "env", "remove", "--link", link)
		if err != nil {
			return fmt.Errorf("the link is removed, but the user environment was not cleaned up; run the command again: %w", err)
		}
		changed = changed || environment.Changed
	}
	message := "Switch is already off"
	if changed {
		message = "Switch is off"
	}
	if _, err := fmt.Fprintln(cmd.OutOrStdout(), message); err != nil {
		return fmt.Errorf("write switch confirmation: %w", err)
	}
	if changed {
		loggerFromContext(ctx).Info("Open shells that followed the switch still have JAVA_HOME set to the removed link; open new ones")
	}
	return nil
}

// linkHelperResponse holds the fields javms reads from `javms-link --json`; see
// rust/javms-link/README.md. [Claude, 2026-11-30]
type linkHelperResponse struct {
	Schema int  `json:"schema"`
	OK     bool `json:"ok"`
	Error  *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Warnings         []string `json:"warnings"`
	Target           string   `json:"target"`
	HasJava          bool     `json:"has_java"`
	Changed          bool     `json:"changed"`
	JavaHomeChanged  bool     `json:"java_home_changed"`
	PreviousJavaHome *string  `json:"previous_java_home"`
}

// callLinkHelper runs javms-link with --json, passes its warnings on and turns a
// failure into the javms error class, and so the exit code, that fits: usage (2),
// not found (3) or general failure (1). [Claude, 2026-11-30]
func callLinkHelper(ctx context.Context, args ...string) (linkHelperResponse, error) {
	var response linkHelperResponse
	helper, err := findLinkHelper()
	if err != nil {
		return response, err
	}
	// Why not ctx itself: killing the helper between the two renames of a Windows
	// switch would leave no link. Ctrl-C still reaches it through the terminal.
	// [Claude, 2026-11-30]
	runContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), linkHelperTimeout)
	defer cancel()
	stdout, code, runErr := runLinkHelper(runContext, helper, append(args, "--json"))
	if runErr != nil {
		return response, fmt.Errorf("run %s: %w", sanitizeTerminalText(helper), runErr)
	}
	if err := json.Unmarshal(bytes.TrimSpace(stdout), &response); err != nil {
		return response, fmt.Errorf("%s exited with code %d without a readable answer: %w", sanitizeTerminalText(helper), code, err)
	}
	if response.Schema != linkHelperSchema {
		return response, fmt.Errorf("%s speaks version %d, javms needs version %d; install javms and javms-link from the same release",
			sanitizeTerminalText(helper), response.Schema, linkHelperSchema)
	}
	for _, warning := range response.Warnings {
		warnOnce(ctx, errors.New(sanitizeTerminalText(warning)))
	}
	if code == 0 && response.OK {
		return response, nil
	}
	if response.Error == nil {
		return response, fmt.Errorf("%s failed with exit code %d", sanitizeTerminalText(helper), code)
	}
	failure := fmt.Errorf("%s: %s", linkHelperName, sanitizeTerminalText(response.Error.Message))
	switch response.Error.Code {
	case "usage":
		return response, UsageError(failure)
	case "not_found":
		return response, NotFoundError(failure)
	}
	// io, invalid_target, not_a_link, unsupported, restore_failed, bad_environment
	// and unknown codes are general failures; the message says which.
	return response, failure
}

// execLinkHelper runs the helper and returns what it wrote to stdout and its exit
// code. err is set only when it did not run to an exit. [Claude, 2026-11-30]
func execLinkHelper(ctx context.Context, helper string, args []string) ([]byte, int, error) {
	var stdout bytes.Buffer
	command := exec.CommandContext(ctx, helper, args...)
	command.Stdout = &stdout
	command.Stderr = RuntimeFromContext(ctx).Err
	err := command.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() >= 0 {
		return stdout.Bytes(), exit.ExitCode(), nil
	}
	return stdout.Bytes(), 0, err
}

// findLinkHelper looks next to the running javms, following symlinks to it, and
// then on PATH. Why that order: the helper installed with this javms matches it.
// [Claude, 2026-11-30]
func findLinkHelper() (string, error) {
	name := linkHelperName
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	beside := ""
	if executable, err := switchExecutable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(executable); err == nil {
			executable = resolved
		}
		beside = filepath.Join(filepath.Dir(executable), name)
		if info, err := os.Stat(beside); err == nil && info.Mode().IsRegular() {
			return beside, nil
		}
	}
	if found, err := lookPath(linkHelperName); err == nil {
		return found, nil
	}
	return "", fmt.Errorf("%s not found next to javms (%s) or on PATH; 'javms switch' needs it, so install it "+
		"from the same archive as javms, or build it with 'cargo build --release' in rust/javms-link",
		name, sanitizeTerminalText(beside))
}

// switchLinkPath is the absolute path of the link. Why absolute: JAVMS_HOME may
// be relative, and shells keep this path while they change folders. [Claude, 2026-11-30]
func switchLinkPath() (string, error) {
	path, err := filepath.Abs(filepath.Join(cfg.Dir(), switchLinkName))
	if err != nil {
		return "", fmt.Errorf("resolve the switch link: %w", err)
	}
	return path, nil
}

// switchTarget returns what the link stores; ok is false when there is no link.
// Why Readlink and not Lstat: Go reports a Windows junction as no symlink, but
// reads its target. [Claude, 2026-11-30]
func switchTarget() (link, target string, ok bool) {
	link, err := switchLinkPath()
	if err != nil {
		return "", "", false
	}
	target, err = os.Readlink(link)
	if err != nil {
		return link, "", false
	}
	return link, target, true
}

// switchIsOn reports whether the link exists, dangling or not. [Claude, 2026-11-30]
func switchIsOn() bool {
	_, _, on := switchTarget()
	return on
}

// followSwitchLink replaces the switch link at the start of path with its target.
// Why: since Go 1.23, filepath.EvalSymlinks does not follow Windows junctions, so
// `current` and friends would not know the JDK behind JAVA_HOME. [Claude, 2026-11-30]
func followSwitchLink(path string) string {
	link, target, ok := switchTarget()
	if !ok {
		return path
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	if samePath(absolute, link) {
		return target
	}
	if isUnderPath(absolute, link) {
		if rest, err := filepath.Rel(link, absolute); err == nil {
			return filepath.Join(target, rest)
		}
	}
	return path
}

// switchStartupRecords is the environment of a new shell while a switch exists:
// JAVA_HOME is the link and its bin is first on PATH. It replaces the default
// JDK, which would otherwise pin every new shell to one JDK, and drops what a
// parent shell's `use` left, as the default does. ok is false without a switch,
// and then startup is exactly upstream's. [Claude, 2026-11-30]
func switchStartupRecords(ctx context.Context, env []string) ([]string, bool) {
	link, _, ok := switchTarget()
	if !ok {
		return nil, false
	}
	// A dangling link is still applied, so that the next switch reaches this shell.
	if info, err := os.Stat(filepath.Join(link, "bin")); err != nil || !info.IsDir() {
		warnOnce(ctx, errors.New("the switched-on JDK is gone; run 'javms switch <selector>' or 'javms switch --off'"))
	}
	bin := filepath.Join(link, "bin")
	current, hadPath := lookupEnvironmentValue(env, "PATH")
	active, _ := activeJavaHome(env)
	remaining, hasEntries := stripManagedJDKPathsWithPresence(current, active)
	path := bin
	if hadPath && hasEntries {
		kept := slices.DeleteFunc(filepath.SplitList(remaining), func(entry string) bool { return samePath(entry, bin) })
		// An empty PATH splits into nothing, but it stands for one empty entry.
		if remaining == "" {
			kept = []string{""}
		}
		if len(kept) > 0 {
			path += string(os.PathListSeparator) + strings.Join(kept, string(os.PathListSeparator))
		}
	}
	return []string{
		"SET\tPATH\t" + path,
		"SET\tJAVA_HOME\t" + link,
		"UNSET\t" + javaHomeBeforeJavmKey,
		"UNSET\t" + activeJavaHomeKey,
	}, true
}

// warnIfSwitchBroke warns when the link no longer leads to a Java, which breaks
// every shell that follows it. It runs after a JDK or a system@ link is removed.
// Why only a warning: removing a pinned JDK warns too. Why no repointing: the link
// stores one JDK, not a selector that could pick its successor. [Claude, 2026-11-30]
func warnIfSwitchBroke(ctx context.Context) {
	link, target, ok := switchTarget()
	if !ok {
		return
	}
	java := "java"
	if runtime.GOOS == "windows" {
		java += ".exe"
	}
	// Only "does not exist" counts; any other failure proves nothing.
	if _, err := os.Stat(filepath.Join(link, "bin", java)); errors.Is(err, fs.ErrNotExist) {
		warnOnce(ctx, fmt.Errorf("javms switch pointed at %s, which is gone, so shells that follow the switch have no Java; "+
			"run 'javms switch <selector>' or 'javms switch --off'", sanitizeTerminalText(target)))
	}
}

// addSwitchHolder adds the switch to what still selects identifier, so that update
// keeps that build. Why: the link stores one exact JDK, like a pin to an exact
// version, and removing the build would leave it dangling. [Claude, 2026-11-30]
func addSwitchHolder(ctx context.Context, holders []string, identifier string) []string {
	_, target, ok := switchTarget()
	if !ok {
		return holders
	}
	dir := jdkDirKey(filepath.Join(cfg.Dir(), "jdk", identifier))
	home := jdkDirKey(target)
	if home != dir && !isUnderPath(home, dir) {
		return holders
	}
	loggerFromContext(ctx).Infof("javms switch is on %s; run 'javms switch <selector>' to move to another build", sanitizeTerminalText(identifier))
	return append(holders, "javms switch")
}

// warnDefaultShadowed tells why a new default has no effect yet.
// [Claude, 2026-11-30]
func warnDefaultShadowed(ctx context.Context) {
	if switchIsOn() {
		warnOnce(ctx, errors.New("a switch is on, so new shells follow it instead of the default; run 'javms switch --off' to use the default"))
	}
}

// refuseSwitchLink rejects a path through the switch link where a fixed JDK is
// meant. Why: a system@ link to it would change with every switch, and switching
// to that JDK would make the link point at itself. [Claude, 2026-11-30]
func refuseSwitchLink(dir string) error {
	link, err := switchLinkPath()
	if err != nil {
		return err
	}
	// A few hops cover a symlink to the link; more would be a loop.
	path := dir
	for range 8 {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil
		}
		if samePath(absolute, link) || isUnderPath(absolute, link) {
			return UsageError(fmt.Errorf("%s leads through the javms switch link, which changes with every switch; use the JDK's own path",
				sanitizeTerminalText(dir)))
		}
		next, err := os.Readlink(absolute)
		if err != nil {
			return nil
		}
		if !filepath.IsAbs(next) {
			next = filepath.Join(filepath.Dir(absolute), next)
		}
		path = next
	}
	return nil
}

// firstJavaDir returns the first folder of a Windows Path value that holds
// java.exe, or "". The caller supplies variable expansion and the file check, so
// that the parsing is testable on any system. [Claude, 2026-11-30]
func firstJavaDir(pathValue string, expand func(string) string, hasJava func(dir string) bool) string {
	for entry := range strings.SplitSeq(pathValue, ";") {
		dir := expand(strings.Trim(strings.TrimSpace(entry), `"`))
		if dir != "" && hasJava(dir) {
			return dir
		}
	}
	return ""
}
