// Tests for `javms switch` and for the commands that must stay correct around the
// switch link. A stand-in replaces javms-link, so no test needs the Rust build;
// the real pair is run by hand and by the Windows smoke test. [Claude, 2026-11-30]

package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/felipebz/javm/cfg"
	"github.com/felipebz/javm/discovery"
	log "github.com/sirupsen/logrus"
)

// fakeLinkHelper records the helper calls javms makes and acts them out with a
// symlink. env holds the answer to the Windows-only env commands. [Claude, 2026-11-30]
type fakeLinkHelper struct {
	calls []string
	env   map[string]any
}

func (f *fakeLinkHelper) run(_ context.Context, _ string, args []string) ([]byte, int, error) {
	f.calls = append(f.calls, strings.Join(args, " "))
	value := func(name string) string {
		if i := slices.Index(args, name); i >= 0 {
			return args[i+1]
		}
		return ""
	}
	link := value("--link")
	answer := map[string]any{"schema": 1, "ok": true, "warnings": []string{}}
	code := 0
	switch args[0] {
	case "set":
		_ = os.Remove(link)
		if err := os.Symlink(value("--target"), link); err != nil {
			return nil, 0, err
		}
		answer["changed"] = true
	case "show":
		target, err := os.Readlink(link)
		if err != nil {
			code = 4
			answer["ok"] = false
			answer["error"] = map[string]string{"code": "not_found", "message": "no link"}
			break
		}
		_, statErr := os.Stat(fakeJavaPath(link))
		answer["target"], answer["has_java"] = target, statErr == nil
	case "remove":
		answer["changed"] = os.Remove(link) == nil
	case "env":
		for key, v := range f.env {
			answer[key] = v
		}
	}
	data, err := json.Marshal(answer)
	return data, code, err
}

// setupSwitch makes a temporary JAVMS_HOME with two managed JDKs, a fake helper
// and a javms binary with javms-link beside it. [Claude, 2026-11-30]
func setupSwitch(t *testing.T) *fakeLinkHelper {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in helper needs symlinks; the Windows smoke test runs the real one")
	}
	setupUninstallPins(t, map[string]string{"temurin@21.0.4": "21.0.4+7", "temurin@17.0.2": "17.0.2+8"}, nil)
	for _, key := range []string{"JAVMS_ACTIVE_JAVA_HOME", "JAVA_HOME_BEFORE_JAVMS", "JAVA_HOME"} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	install := t.TempDir()
	writeExecutable(t, filepath.Join(install, "javms-link"))
	fake := &fakeLinkHelper{}
	originalRun, originalExecutable, originalMachine, originalGOOS := runLinkHelper, switchExecutable, machineJavaDir, hostGOOS
	runLinkHelper = fake.run
	switchExecutable = func() (string, error) { return filepath.Join(install, "javms"), nil }
	machineJavaDir = func() string { return "" }
	t.Cleanup(func() {
		runLinkHelper, switchExecutable, machineJavaDir, hostGOOS = originalRun, originalExecutable, originalMachine, originalGOOS
	})
	return fake
}

// writeExecutable creates a placeholder program at path. [Claude, 2026-11-30]
func writeExecutable(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// infoLogContext also records info messages, which contextWithLogBuffer drops.
// [Claude, 2026-11-30]
func infoLogContext() (context.Context, *bytes.Buffer) {
	var logs bytes.Buffer
	logger := log.New()
	logger.SetOutput(&logs)
	return WithRuntime(context.Background(), Runtime{Logger: logger, Err: &bytes.Buffer{}}), &logs
}

// runSwitch runs `javms switch` and returns stdout, the log and the error.
// [Claude, 2026-11-30]
func runSwitch(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	ctx, logs := infoLogContext()
	cmd := NewSwitchCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SilenceUsage = true
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(ctx)
	return out.String(), logs.String(), err
}

// mustSwitch is runSwitch for calls that have to succeed. [Claude, 2026-11-30]
func mustSwitch(t *testing.T, args ...string) (string, string) {
	t.Helper()
	out, logs, err := runSwitch(t, args...)
	if err != nil {
		t.Fatalf("switch %v: %v", args, err)
	}
	return out, logs
}

// testSwitchLink is the link path in the temporary JAVMS_HOME. [Claude, 2026-11-30]
func testSwitchLink(t *testing.T) string {
	t.Helper()
	link, err := switchLinkPath()
	if err != nil {
		t.Fatal(err)
	}
	return link
}

// managedHome is the Java home of a managed test JDK. [Claude, 2026-11-30]
func managedHome(identifier string) string {
	return filepath.FromSlash(discovery.ExpectedJDKDir(filepath.Join(cfg.Dir(), "jdk", identifier), runtime.GOOS))
}

// If this fails, switch points the link somewhere else than `use` would, or not
// at the Java home. [Claude, 2026-11-30]
func TestSwitchPointsLinkAtTheJavaHome(t *testing.T) {
	fake := setupSwitch(t)
	out, _ := mustSwitch(t, "temurin@21")
	link := testSwitchLink(t)
	want := "set --link " + link + " --target " + managedHome("temurin@21.0.4") + " --json"
	if !slices.Equal(fake.calls, []string{want}) {
		t.Fatalf("helper calls = %q, want %q", fake.calls, want)
	}
	if link != filepath.Join(cfg.Dir(), "current") {
		t.Fatalf("link = %q, want current in the data folder", link)
	}
	if !strings.Contains(out, "Switched to temurin@21.0.4") {
		t.Fatalf("output = %q", out)
	}
	if show, _ := mustSwitch(t, "--show"); show != "temurin@21.0.4\n" {
		t.Fatalf("--show = %q", show)
	}
}

// If this fails, switch without a selector ignores .java-version. [Claude, 2026-11-30]
func TestSwitchReadsJavaVersionFile(t *testing.T) {
	setupSwitch(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".java-version"), []byte("17\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if out, _ := mustSwitch(t); !strings.Contains(out, "temurin@17.0.2") {
		t.Fatalf("output = %q", out)
	}
}

// If this fails, a flag mix is accepted and one of them silently ignored. [Claude, 2026-11-30]
func TestSwitchRejectsConflictingArguments(t *testing.T) {
	fake := setupSwitch(t)
	for _, args := range [][]string{{"--show", "--off"}, {"--show", "21"}, {"--off", "21"}} {
		if _, _, err := runSwitch(t, args...); !errors.Is(err, ErrUsage) {
			t.Errorf("switch %v error = %v, want usage", args, err)
		}
	}
	if len(fake.calls) != 0 {
		t.Fatalf("helper was called: %q", fake.calls)
	}
}

// If this fails, scripts get the wrong exit code for a helper failure. [Claude, 2026-11-30]
func TestLinkHelperErrorClasses(t *testing.T) {
	setupSwitch(t)
	tests := []struct {
		code     int
		name     string
		usage    bool
		notFound bool
	}{
		{1, "io", false, false},
		{2, "usage", true, false},
		{3, "invalid_target", false, false},
		{4, "not_found", false, true},
		{5, "not_a_link", false, false},
		{6, "unsupported", false, false},
		{7, "restore_failed", false, false},
		{8, "bad_environment", false, false},
	}
	for _, test := range tests {
		runLinkHelper = func(context.Context, string, []string) ([]byte, int, error) {
			return fmt.Appendf(nil, `{"schema":1,"ok":false,"error":{"code":%q,"message":"boom"}}`+"\n", test.name), test.code, nil
		}
		_, err := callLinkHelper(context.Background(), "show")
		if err == nil || !strings.Contains(err.Error(), "boom") ||
			errors.Is(err, ErrUsage) != test.usage || errors.Is(err, ErrNotFound) != test.notFound {
			t.Errorf("%s: error = %v", test.name, err)
		}
	}
}

// If this fails, javms trusts an answer it cannot read: from a panic, or from a
// javms-link of another version. [Claude, 2026-11-30]
func TestLinkHelperUnreadableAnswers(t *testing.T) {
	setupSwitch(t)
	for name, test := range map[string]struct {
		stdout string
		code   int
		want   string
	}{
		"panic":        {"", 101, "exited with code 101"},
		"newer schema": {`{"schema":2,"ok":true}`, 0, "speaks version 2"},
		"failed code":  {`{"schema":1,"ok":true}`, 1, "exit code 1"},
	} {
		runLinkHelper = func(context.Context, string, []string) ([]byte, int, error) {
			return []byte(test.stdout), test.code, nil
		}
		if _, err := callLinkHelper(context.Background(), "show"); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: error = %v, want %q", name, err, test.want)
		}
	}
}

// TestLinkHelperProcess is not a test: it is the child of the next one. [Claude, 2026-11-30]
func TestLinkHelperProcess(t *testing.T) {
	if os.Getenv("JAVMS_TEST_LINK_HELPER") != "1" {
		return
	}
	fmt.Println(`{"schema":1}`)
	os.Exit(7)
}

// If this fails, the helper's exit code or output is lost on the way. [Claude, 2026-11-30]
func TestExecLinkHelperReportsExitCode(t *testing.T) {
	t.Setenv("JAVMS_TEST_LINK_HELPER", "1")
	stdout, code, err := execLinkHelper(context.Background(), os.Args[0], []string{"-test.run=^TestLinkHelperProcess$"})
	if err != nil || code != 7 || !strings.HasPrefix(string(stdout), `{"schema":1}`) {
		t.Fatalf("stdout %q, code %d, error %v", stdout, code, err)
	}
	if _, _, err := execLinkHelper(context.Background(), filepath.Join(t.TempDir(), "missing"), nil); err == nil {
		t.Fatal("a helper that cannot start reported no error")
	}
}

// If this fails, javms runs another javms-link than the one installed with it, or
// does not say what is missing. [Claude, 2026-11-30]
func TestFindLinkHelper(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks requires privileges on Windows")
	}
	originalExecutable, originalLookPath := switchExecutable, lookPath
	t.Cleanup(func() { switchExecutable, lookPath = originalExecutable, originalLookPath })
	install, bin := t.TempDir(), t.TempDir()
	writeExecutable(t, filepath.Join(install, "javms"))
	writeExecutable(t, filepath.Join(install, "javms-link"))
	if err := os.Symlink(filepath.Join(install, "javms"), filepath.Join(bin, "javms")); err != nil {
		t.Fatal(err)
	}
	switchExecutable = func() (string, error) { return filepath.Join(bin, "javms"), nil }
	lookPath = func(string) (string, error) { return "/on/path/javms-link", nil }

	got, err := findLinkHelper()
	resolved, _ := filepath.EvalSymlinks(filepath.Join(install, "javms-link"))
	if err != nil || got != resolved {
		t.Fatalf("beside the resolved javms: got %q, %v, want %q", got, err, resolved)
	}
	if err := os.Remove(filepath.Join(install, "javms-link")); err != nil {
		t.Fatal(err)
	}
	if got, err := findLinkHelper(); err != nil || got != "/on/path/javms-link" {
		t.Fatalf("from PATH: got %q, %v", got, err)
	}
	lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	if _, err := findLinkHelper(); err == nil || !strings.Contains(err.Error(), "javms-link not found next to javms") {
		t.Fatalf("missing helper error = %v", err)
	}
}

// If this fails, discovery lists the switch link as one more JDK. [Claude, 2026-11-30]
func TestSwitchLinkIsNotDiscovered(t *testing.T) {
	setupSwitch(t)
	mustSwitch(t, "temurin@21")
	jdks, err := discovery.NewJavmSource().Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(jdks) != 2 {
		t.Fatalf("discovered %v, want only the two managed JDKs", jdks)
	}
}

// If this fails on Windows, `current` does not know the JDK behind the junction;
// Unix would hide it, so the function is tested directly. [Claude, 2026-11-30]
func TestFollowSwitchLink(t *testing.T) {
	setupSwitch(t)
	mustSwitch(t, "temurin@21")
	link, home := testSwitchLink(t), managedHome("temurin@21.0.4")
	for path, want := range map[string]string{
		link:                               home,
		filepath.Join(link, "bin", "java"): filepath.Join(home, "bin", "java"),
		link + "-other":                    link + "-other",
		cfg.Dir():                          cfg.Dir(),
	} {
		if got := followSwitchLink(path); got != want {
			t.Errorf("followSwitchLink(%q) = %q, want %q", path, got, want)
		}
	}
}

// shellEnvironment applies use records to env, as the shell wrappers do.
// [Claude, 2026-11-30]
func shellEnvironment(env, records []string) []string {
	for _, record := range records {
		fields := strings.Split(record, "\t")
		env = slices.DeleteFunc(env, func(entry string) bool { return strings.HasPrefix(entry, fields[1]+"=") })
		if fields[0] == "SET" {
			env = append(env, fields[1]+"="+fields[2])
		}
	}
	return env
}

// If this fails, a new shell does not use the link, keeps a parent shell's `use`,
// or is pinned by the default JDK so that a later switch does not reach it.
// [Claude, 2026-11-30]
func TestStartupUsesLinkInsteadOfDefault(t *testing.T) {
	setupSwitch(t)
	if err := SetDefaultVersion("temurin@17"); err != nil {
		t.Fatal(err)
	}
	mustSwitch(t, "temurin@21")
	link := testSwitchLink(t)
	linkBin := filepath.Join(link, "bin")
	parent := filepath.Join(managedHome("temurin@17.0.2"), "bin")
	sep := string(os.PathListSeparator)
	t.Setenv("PATH", strings.Join([]string{parent, "/usr/bin", linkBin, "/bin"}, sep))
	t.Setenv("JAVA_HOME", managedHome("temurin@17.0.2"))
	t.Setenv(activeJavaHomeKey, managedHome("temurin@17.0.2"))
	t.Setenv(javaHomeBeforeJavmKey, "/original")

	got := useDefaultRecords(t, context.Background())
	want := strings.Join([]string{
		"SET\tPATH\t" + strings.Join([]string{linkBin, "/usr/bin", "/bin"}, sep),
		"SET\tJAVA_HOME\t" + link,
		"UNSET\t" + javaHomeBeforeJavmKey,
		"UNSET\t" + activeJavaHomeKey,
	}, "\n") + "\n"
	if got != want {
		t.Fatalf("records =\n%swant\n%s", got, want)
	}

	// With the switch off, the default applies again.
	mustSwitch(t, "--off")
	if got := useDefaultRecords(t, context.Background()); !strings.Contains(got, "SET\tJAVA_HOME\t"+managedHome("temurin@17.0.2")) {
		t.Fatalf("records after --off = %q, want the default", got)
	}
}

// If this fails, init changes the shells of someone who never uses switch, or a
// shell started after a switch ignores it. [Claude, 2026-11-30]
func TestInitAppliesSwitchOnlyWhenOn(t *testing.T) {
	setupSwitch(t)
	shells := []string{"bash", "zsh", "fish", "nu"}
	for _, shell := range shells {
		if strings.Contains(initScript(t, shell), "javms use --default") {
			t.Errorf("%s: init without switch or default runs use --default", shell)
		}
	}
	mustSwitch(t, "temurin@21")
	for _, shell := range shells {
		script := initScript(t, shell)
		if !strings.Contains(script, "javms use --default") {
			t.Errorf("%s: init with a switch does not run use --default", shell)
		}
		// The JDK must not be written into the script: it would stop following.
		if strings.Contains(script, "temurin@21") {
			t.Errorf("%s: init names the switched JDK", shell)
		}
	}
}

// If this fails, `use` in a shell on the link is not an override: deactivate does
// not return to the link, or the link is replaced by the JDK behind it.
// [Claude, 2026-11-30]
func TestUseAndDeactivateReturnToLink(t *testing.T) {
	setupSwitch(t)
	mustSwitch(t, "temurin@21")
	link := testSwitchLink(t)
	records, ok := switchStartupRecords(context.Background(), []string{"PATH=/usr/bin"})
	if !ok {
		t.Fatal("no startup records")
	}
	onLink := shellEnvironment([]string{"PATH=/usr/bin"}, records)

	used, err := useRecords(filepath.Join(cfg.Dir(), "jdk", "temurin@17.0.2"), onLink)
	if err != nil {
		t.Fatal(err)
	}
	overridden := shellEnvironment(slices.Clone(onLink), used)
	if home, _ := lookupEnvironmentValue(overridden, "JAVA_HOME"); home != managedHome("temurin@17.0.2") {
		t.Fatalf("JAVA_HOME after use = %q", home)
	}
	path, _ := lookupEnvironmentValue(overridden, "PATH")
	if entries := filepath.SplitList(path); entries[0] != filepath.Join(managedHome("temurin@17.0.2"), "bin") {
		t.Fatalf("PATH after use = %q, want the JDK before the link", path)
	}

	restored := shellEnvironment(overridden, deactivateRecords(overridden))
	slices.Sort(restored)
	slices.Sort(onLink)
	if !slices.Equal(restored, onLink) {
		t.Fatalf("after deactivate = %q, want %q", restored, onLink)
	}
	if home, _ := lookupEnvironmentValue(restored, "JAVA_HOME"); home != link {
		t.Fatalf("JAVA_HOME = %q, want the link", home)
	}
}

// If this fails, `current` or `which` are wrong in a shell on the link.
// [Claude, 2026-11-30]
func TestCurrentInShellOnLink(t *testing.T) {
	setupSwitch(t)
	mustSwitch(t, "temurin@21")
	link := testSwitchLink(t)
	t.Setenv("JAVA_HOME", link)
	t.Setenv("PATH", filepath.Join(link, "bin"))
	for _, want := range []string{"temurin@21.0.4", "temurin@17.0.2"} {
		got, err := current(context.Background())
		if err != nil || got != want {
			t.Fatalf("current = %q, %v, want %q", got, err, want)
		}
		// The same open shell follows the next switch.
		mustSwitch(t, "temurin@17")
	}
}

// If this fails, switch run in a shell that does not follow says nothing.
// [Claude, 2026-11-30]
func TestSwitchExplainsShellsThatDoNotFollow(t *testing.T) {
	setupSwitch(t)
	if _, logs := mustSwitch(t, "temurin@21"); !strings.Contains(logs, "This shell does not follow the switch") {
		t.Fatalf("logs = %q", logs)
	}
	link := testSwitchLink(t)
	t.Setenv("JAVA_HOME", link)
	if _, logs := mustSwitch(t, "temurin@21"); logs != "" {
		t.Fatalf("logs in a shell on the link = %q, want none", logs)
	}
	t.Setenv("JAVA_HOME", managedHome("temurin@17.0.2"))
	t.Setenv(activeJavaHomeKey, managedHome("temurin@17.0.2"))
	t.Setenv(javaHomeBeforeJavmKey, link)
	if _, logs := mustSwitch(t, "temurin@21"); !strings.Contains(logs, "run 'javms deactivate'") {
		t.Fatalf("logs under use = %q", logs)
	}
	t.Setenv(javaHomeBeforeJavmKey, "/original")
	if _, logs := mustSwitch(t, "temurin@21"); !strings.Contains(logs, "open a new shell") {
		t.Fatalf("logs under use from another JAVA_HOME = %q", logs)
	}
}

// If this fails, removing the switched JDK leaves every shell without Java and
// says nothing. [Claude, 2026-11-30]
func TestUninstallWarnsAboutDanglingSwitch(t *testing.T) {
	setupSwitch(t)
	mustSwitch(t, "temurin@21")
	if logs := uninstallLogged(t, "temurin@17").String(); strings.Contains(logs, "javms switch pointed at") {
		t.Fatalf("uninstall of another JDK warned: %q", logs)
	}
	logs := uninstallLogged(t, "temurin@21").String()
	if !strings.Contains(logs, "javms switch pointed at") {
		t.Fatalf("logs = %q, want a dangling switch warning", logs)
	}
	if _, _, err := runSwitch(t, "--show"); !errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), "is gone") {
		t.Fatalf("--show of a dangling switch = %v", err)
	}
}

// If this fails, removing the system@ link behind the switch dangles it silently.
// [Claude, 2026-11-30]
func TestUnlinkWarnsAboutDanglingSwitch(t *testing.T) {
	setupSwitch(t)
	external := t.TempDir()
	makeFakeJDK(t, external, runtime.GOOS == "darwin")
	systemLink := filepath.Join(cfg.Dir(), "jdk", "system@8.0.1")
	if err := os.Symlink(external, systemLink); err != nil {
		t.Fatal(err)
	}
	home := filepath.FromSlash(discovery.ExpectedJDKDir(systemLink, runtime.GOOS))
	if err := os.Symlink(home, testSwitchLink(t)); err != nil {
		t.Fatal(err)
	}
	ctx, logs := contextWithLogBuffer(context.Background())
	if err := unlinkJDK(ctx, "system@8.0.1"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "javms switch pointed at") {
		t.Fatalf("logs = %q", logs.String())
	}
}

// If this fails, update removes the build the switch points at and every shell
// loses Java. [Claude, 2026-11-30]
func TestUpdateKeepsSwitchedBuild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks requires privileges on Windows")
	}
	client := temurinUpdateFixture(t)
	managedDiscoveryOnly(t)
	if err := os.Symlink(managedHome("temurin@25.0.4"), testSwitchLink(t)); err != nil {
		t.Fatal(err)
	}
	ctx, logs := infoLogContext()
	if err := runUpdate(ctx, client, &bytes.Buffer{}, "temurin@25", updateOptions{}); err != nil {
		t.Fatal(err)
	}
	assertExists(t, "temurin@25.0.4", true)
	assertExists(t, "temurin@25.0.5", true)
	if !strings.Contains(logs.String(), "still selected by javms switch") {
		t.Fatalf("logs = %q", logs.String())
	}
}

// If this fails, `javms default` seems to work while new shells ignore it.
// [Claude, 2026-11-30]
func TestDefaultWarnsWhileSwitchIsOn(t *testing.T) {
	setupSwitch(t)
	mustSwitch(t, "temurin@21")
	ctx, logs := contextWithLogBuffer(context.Background())
	cmd := NewDefaultCommand()
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetArgs([]string{"17"})
	if err := cmd.ExecuteContext(ctx); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "new shells follow it instead of the default") {
		t.Fatalf("logs = %q", logs.String())
	}
}

// If this fails, `javms link` can register the switch link as a fixed JDK, which
// would change with every switch and could make the link point at itself.
// [Claude, 2026-11-30]
func TestLinkRefusesSwitchLink(t *testing.T) {
	setupSwitch(t)
	mustSwitch(t, "temurin@21")
	link := testSwitchLink(t)
	indirect := filepath.Join(t.TempDir(), "jdk-now")
	if err := os.Symlink(link, indirect); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{link, filepath.Join(link, "bin"), indirect} {
		if err := linkJDK(context.Background(), dir, "21-now"); !errors.Is(err, ErrUsage) || !strings.Contains(err.Error(), "switch link") {
			t.Errorf("link %s error = %v, want refusal", dir, err)
		}
	}
}

// If this fails, the Windows steps are skipped or in the wrong order, or the user
// is not told what a switch cannot do for them. [Claude, 2026-11-30]
func TestSwitchOnWindowsSetsUserEnvironment(t *testing.T) {
	fake := setupSwitch(t)
	hostGOOS = "windows"
	machineJavaDir = func() string { return `C:\Program Files\Common Files\Oracle\Java\javapath` }
	fake.env = map[string]any{"changed": true, "java_home_changed": true, "previous_java_home": `C:\old-jdk`}
	_, logs := mustSwitch(t, "temurin@21")
	link := testSwitchLink(t)
	if len(fake.calls) != 2 || fake.calls[1] != "env set --link "+link+" --json" {
		t.Fatalf("helper calls = %q, want set, then env set", fake.calls)
	}
	for _, want := range []string{`JAVA_HOME was C:\\old-jdk`, "Open a new console", "Oracle"} {
		if !strings.Contains(logs, want) {
			t.Errorf("logs = %q, want %q", logs, want)
		}
	}
	if n := strings.Count(logs, "Open a new console"); n != 1 {
		t.Errorf("new-console message printed %d times", n)
	}

	// Set up and on the link: nothing more to say about the console.
	machineJavaDir = func() string { return "" }
	fake.env = map[string]any{"changed": false}
	t.Setenv("JAVA_HOME", link)
	if _, logs := mustSwitch(t, "temurin@17"); logs != "" {
		t.Errorf("logs on the next switch = %q, want none", logs)
	}

	fake.calls = nil
	mustSwitch(t, "--off")
	if want := []string{"remove --link " + link + " --json", "env remove --link " + link + " --json"}; !slices.Equal(fake.calls, want) {
		t.Fatalf("--off calls = %q, want %q", fake.calls, want)
	}
}

// If this fails, the user variables are touched on macOS or Linux. [Claude, 2026-11-30]
func TestSwitchOnUnixNeverCallsEnv(t *testing.T) {
	fake := setupSwitch(t)
	hostGOOS = "linux"
	mustSwitch(t, "temurin@21")
	mustSwitch(t, "--off")
	for _, call := range fake.calls {
		if strings.HasPrefix(call, "env ") {
			t.Fatalf("helper calls = %q", fake.calls)
		}
	}
	if out, _ := mustSwitch(t, "--off"); out != "Switch is already off\n" {
		t.Fatalf("second --off = %q", out)
	}
	if _, _, err := runSwitch(t, "--show"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("--show while off = %v, want not found", err)
	}
}

// If this fails, the machine Path warning misses a Java or points at the wrong
// folder. [Claude, 2026-11-30]
func TestFirstJavaDir(t *testing.T) {
	expand := func(s string) string { return strings.ReplaceAll(s, "%ROOT%", `C:\Windows`) }
	hasJava := func(dir string) bool { return dir == `C:\Windows\System32` || dir == `C:\Program Files\Java\bin` }
	for value, want := range map[string]string{
		`C:\tools;%ROOT%\System32;C:\Program Files\Java\bin`: `C:\Windows\System32`,
		`;;"C:\Program Files\Java\bin";`:                     `C:\Program Files\Java\bin`,
		`C:\tools`:                                           "",
		``:                                                   "",
	} {
		if got := firstJavaDir(value, expand, hasJava); got != want {
			t.Errorf("firstJavaDir(%q) = %q, want %q", value, got, want)
		}
	}
}
