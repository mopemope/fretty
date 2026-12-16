package config

import (
	"fmt"
	"os"
	"testing"
)

func TestRoomRole(t *testing.T) {
	path := t.TempDir() + "/room.json"
	for _, role := range []string{"room", "reverb"} {
		for _, kind := range []string{"ir", "nam"} {
			rig := fmt.Sprintf(`{"schema_version":1,"name":"room","input_db":0,"output_db":0,"blocks":[{"id":"r","kind":%q,"role":%q,"file":"r.wav"}]}`, kind, role)
			if err := os.WriteFile(path, []byte(rig), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadRig(path); (err == nil) != (kind == "ir") {
				t.Fatal(role, kind, err)
			}
		}
	}
}
