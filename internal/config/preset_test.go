package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const clean = `{"schema_version":1,"name":"Clean","model_file":"amps/clean.nam","input_db":0,"output_db":-6}`

func TestLoadPreset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clean.json")
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AMPS", t.TempDir())
	for _, model := range []string{"amps/clean.nam", "~/clean.nam", "$AMPS/clean.nam", "/opt/amps/../clean.nam"} {
		body := strings.Replace(clean, "amps/clean.nam", model, 1)
		body += strings.Repeat(" ", maxBytes-len(body))
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		p, err := LoadPreset(path)
		want := model
		if !filepath.IsAbs(model) {
			want = filepath.Join(filepath.Dir(path), model)
		}
		if err != nil || p != (Preset{Name: "Clean", ModelFile: want, OutputDB: -6}) {
			t.Fatalf("%+v, %v", p, err)
		}
	}
}

func TestPresetValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preset.json")
	check := func(body string, valid bool) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadPreset(path); (err == nil) != valid {
			t.Fatalf("unexpected result for %.120s: %v", body, err)
		}
	}
	for _, field := range []string{`"schema_version":1`, `"name":"Clean"`, `"model_file":"amps/clean.nam"`, `"input_db":0`, `"output_db":-6`} {
		key, _, _ := strings.Cut(field, ":")
		missing := strings.Replace(clean, field+",", "", 1)
		if missing == clean {
			missing = strings.Replace(clean, ","+field, "", 1)
		}
		check(missing, false)
		check(strings.Replace(clean, field, key+":null", 1), false)
		check(strings.Replace(clean, field, field+","+field, 1), false)
	}
	for _, extra := range []string{`"audio":{}`, `"input_device":"x"`, `"muted":false`, `"unknown":0`, `"na\u006de":"other"`} {
		check("{"+extra+","+clean[1:], false)
	}
	for _, change := range [][2]string{{":1,", ":2,"}, {"Clean", "　 "}, {"Clean", "\xff"}, {"amps/clean.nam", ` \t`}, {"name", "Name"}} {
		check(strings.Replace(clean, change[0], change[1], 1), false)
	}
	for _, field := range []string{`"input_db":0`, `"output_db":-6`} {
		key, _, _ := strings.Cut(field, ":")
		for _, value := range []string{"-60", "12", "-61", "13", "1.5", "1.0", `"0"`, "true"} {
			check(strings.Replace(clean, field, fmt.Sprintf("%s:%s", key, value), 1), value == "-60" || value == "12")
		}
	}
	check(clean+" {}", false)
	check(clean+strings.Repeat(" ", maxBytes+1-len(clean)), false)
}
