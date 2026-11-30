package useragent

import "testing"

func TestFormat(t *testing.T) {
	for version, want := range map[string]string{
		"1.0.0": "javms/1.0.0 (+https://github.com/Git-North/javms)",
		"1.0.1-0.20261125120000-abcdef123456+dirty": "javms/1.0.1-0.20261125120000-abcdef123456+dirty (+https://github.com/Git-North/javms)",
		"":            "javms/dev (+https://github.com/Git-North/javms)",
		"1.0 beta":    "javms/dev (+https://github.com/Git-North/javms)",
		"1.0/2":       "javms/dev (+https://github.com/Git-North/javms)",
		"1.0(x)":      "javms/dev (+https://github.com/Git-North/javms)",
		"1.0\r\nX: y": "javms/dev (+https://github.com/Git-North/javms)",
		"1.0\x1b":     "javms/dev (+https://github.com/Git-North/javms)",
	} {
		if got := Format(version); got != want {
			t.Errorf("Format(%q) = %q, want %q", version, got, want)
		}
	}
}

func TestOrDefault(t *testing.T) {
	if got := OrDefault(""); got != "javms/dev (+https://github.com/Git-North/javms)" {
		t.Errorf("OrDefault(\"\") = %q", got)
	}
	if got := OrDefault("javms/1.0.0 (+https://github.com/Git-North/javms)"); got != "javms/1.0.0 (+https://github.com/Git-North/javms)" {
		t.Errorf("OrDefault kept %q", got)
	}
}
