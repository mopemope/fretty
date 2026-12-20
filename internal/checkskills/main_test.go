package main

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestCheck(t *testing.T) {
	const index = "| DSP | [amp](.agents/skills/amp/SKILL.md) |\n"
	const header = "---\nname: amp\ndescription: DSP: 波形\n---\n"
	const file = ".agents/skills/amp/SKILL.md"
	const body = "## 検証\n[ここ](#検証) [説明](../../../README.md#nam-波形) [外部](https://example.org)\n"
	for _, tc := range []struct{ name, agents, skill, want string }{
		{"valid", index, header + body, ""},
		{"missing header", index, body, "delimiter"},
		{"wrong name", index, strings.Replace(header, "amp", "wrong", 1), "name: amp"},
		{"missing name", index, "---\ndescription: DSP\n---\n", "name: amp"},
		{"duplicate", index, header[:4] + "name: amp\n" + header[4:], "duplicate name"},
		{"blank", index, "---\nname: amp\ndescription:   \n---\n", "description"},
		{"missing description", index, "---\nname: amp\n---\n", "description"},
		{"folded description", index, "---\nname: amp\ndescription: >-\n  DSP\n---\n", "one line"},
		{"literal description", index, "---\nname: amp\ndescription: |\n  DSP\n---\n", "one line"},
		{"numeric description", index, "---\nname: amp\ndescription: 12\n---\n", ""},
		{"unlisted", "```\n" + index + "```", header, "table entry"},
		{"listed twice", index + index, header, "found 2"},
		{"wrong label", strings.Replace(index, "[amp]", "[other]", 1), header, "skill label"},
		{"stale", index + "| [old](.agents/skills/old/SKILL.md) |", header, "old/SKILL.md"},
		{"broken link", index, header + "[file](missing.go)", file + ":5:"},
		{"missing anchor", index, header + "[file](../../../README.md#old)", "missing heading"},
		{"outside", index, header + "[file](../../../../outside)", "invalid local link"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fstest.MapFS{
				"AGENTS.md": {Data: []byte(tc.agents)},
				file:        {Data: []byte(tc.skill)},
				"README.md": {Data: []byte("## NAM 波形\n```sh\n# old\n```\n")},
			}
			err := check(root)
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
}
