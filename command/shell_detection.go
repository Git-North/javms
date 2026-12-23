package command

import (
	"os"
	"runtime"
	"strings"
)

type shellIntegrationHint struct {
	name    string
	command string
}

func detectedShellHint() (shellIntegrationHint, bool) {
	if hint, ok := parentShellHint(); ok {
		return hint, true
	}
	return detectShellFromEnvironment(runtime.GOOS, os.LookupEnv)
}

func detectShellFromEnvironment(goos string, lookup func(string) (string, bool)) (shellIntegrationHint, bool) {
	if goos != "windows" {
		if value, ok := lookup("SHELL"); ok {
			return shellIntegrationHintForName(shellName(value))
		}
	}
	return shellIntegrationHint{}, false
}

func shellName(value string) string {
	value = strings.TrimSpace(value)
	if index := strings.LastIndexAny(value, `/\`); index >= 0 {
		value = value[index+1:]
	}
	value = strings.ToLower(value)
	return strings.TrimSuffix(value, ".exe")
}

func shellIntegrationHintForName(name string) (shellIntegrationHint, bool) {
	switch name {
	case "bash":
		return shellIntegrationHint{name: "Bash", command: `eval "$(javms init bash)"`}, true
	case "zsh":
		return shellIntegrationHint{name: "Zsh", command: `eval "$(javms init zsh)"`}, true
	case "fish":
		return shellIntegrationHint{name: "Fish", command: `javms init fish | source`}, true
	case "nu", "nushell":
		return shellIntegrationHint{
			name:    "Nushell",
			command: "javms init nu | save -f ~/.local/share/javms/javms.nu\nsource ~/.local/share/javms/javms.nu",
		}, true
	case "powershell", "pwsh":
		return shellIntegrationHint{name: "PowerShell", command: `iex "$(javms init pwsh)"`}, true
	case "cmd", "command":
		return shellIntegrationHint{
			name: "Command Prompt",
			command: "mkdir \"%LOCALAPPDATA%\\javms\\cmd\" 2>NUL\n" +
				"javms init cmd > \"%LOCALAPPDATA%\\javms\\cmd\\javms.cmd\"\n" +
				"set \"PATH=%LOCALAPPDATA%\\javms\\cmd;%PATH%\"",
		}, true
	default:
		return shellIntegrationHint{}, false
	}
}
