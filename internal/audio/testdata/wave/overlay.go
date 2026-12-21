// With no arguments, expose the production route comparisons. The older
// experimental kernel comparison additionally needs a copy of the NAM package.
package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	const dst = "internal/audio/testdata/wave/probe/"
	const dir = "internal/audio/testdata/wave/"
	files := map[string]string{
		"internal/dsp/wave_probe.go":           dir + "rig.go",
		"internal/audio/wave_budget_test.go":   dir + "budget_test.go",
		"internal/audio/nam_2x_budget_test.go": "internal/audio/testdata/nam_2x_budget_test.go",
		"internal/dsp/nam_2x_probe.go":         "internal/dsp/nam_2x_core_test.go",
	}
	if len(os.Args) == 1 {
		check(json.NewEncoder(os.Stdout).Encode(map[string]any{"Replace": files}))
		return
	}
	if len(os.Args) != 3 {
		panic("usage: overlay [NAM_PACKAGE_DIR TEMP_DIR]")
	}
	src, tmp := os.Args[1], os.Args[2]
	files["internal/audio/vector_test.go"] = dir + "vector_test.go"
	entries, err := os.ReadDir(src)
	check(err)
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		files[dst+name] = filepath.Join(src, name)
	}
	kernel, err := os.ReadFile(files[dst+"kernel.go"])
	check(err)
	signature := []byte("func mac(")
	if bytes.Count(kernel, signature) != 1 {
		panic("unexpected NAM kernel")
	}
	file, err := os.CreateTemp(tmp, "kernel-*.go")
	check(err)
	_, err = file.Write(bytes.Replace(kernel, signature, []byte("func scalarMAC("), 1))
	check(err)
	check(file.Close())
	files[dst+"kernel.go"] = file.Name()
	check(json.NewEncoder(os.Stdout).Encode(map[string]any{"Replace": files}))
}
