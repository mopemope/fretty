// Command checkskills checks the repository's skill index and local references.
package main

import (
	"fmt"
	"io/fs"
	"iter"
	"os"
	"path"
	"regexp"
	"strings"
)

func main() {
	if err := check(os.DirFS(".")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

const skills = ".agents/skills"

func check(root fs.FS) error {
	agents, err := fs.ReadFile(root, "AGENTS.md")
	if err != nil {
		return err
	}
	if err := checkLinks(root, "AGENTS.md", string(agents)); err != nil {
		return err
	}
	dirs, err := fs.ReadDir(root, skills)
	if err != nil {
		return err
	}
	count := 0
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		name := dir.Name()
		file := path.Join(skills, name, "SKILL.md")
		data, err := fs.ReadFile(root, file)
		if err != nil {
			return err
		}
		doc := strings.ReplaceAll(string(data), "\r\n", "\n")
		if err := frontmatter(doc, name); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		if err := checkLinks(root, file, doc); err != nil {
			return err
		}
		entry := "[" + name + "](" + file + ")"
		listed := 0
		for _, line := range markdownLines(string(agents)) {
			if strings.HasPrefix(line, "|") {
				listed += strings.Count(line, entry)
			}
		}
		if listed != 1 {
			return fmt.Errorf("AGENTS.md: expected one table entry for %s, found %d", entry, listed)
		}
		count++
	}
	if count == 0 {
		return fmt.Errorf("%s: no skills found", skills)
	}
	return nil
}

// Skills use one plain key/value per line, not multiline YAML.
func frontmatter(doc, name string) error {
	body, opened := strings.CutPrefix(doc, "---\n")
	header, _, closed := strings.Cut(body, "\n---\n")
	if !opened || !closed {
		return fmt.Errorf("missing frontmatter delimiter")
	}
	fields := map[string]string{}
	for line := range strings.Lines(header) {
		k, v, ok := strings.Cut(line, ":")
		if !ok || (k != "name" && k != "description") {
			continue
		}
		if _, ok := fields[k]; ok {
			return fmt.Errorf("duplicate %s", k)
		}
		fields[k] = strings.TrimSpace(v)
	}
	if fields["name"] != name {
		return fmt.Errorf("expected name: %s", name)
	}
	description := fields["description"]
	if strings.TrimSpace(strings.Trim(description, "\"'")) == "" || strings.HasPrefix(description, "#") {
		return fmt.Errorf("missing description")
	}
	// A block scalar indicator (|, >, |-, >+, ...) starts a multiline value.
	if strings.ContainsAny(description[:1], "|>") && strings.Trim(description[1:], "-+0123456789") == "" {
		return fmt.Errorf("description must be on one line")
	}
	return nil
}

// Support the inline links and ATX headings used by AGENTS.md and SKILL.md.
var link = regexp.MustCompile(`\[([^\]]*)\]\(([^)]*)\)`)
var punctuation = regexp.MustCompile(`[^\pL\pN _-]`)

func markdownLines(doc string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		fenced := false
		for i, line := range strings.Split(doc, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "```") {
				fenced = !fenced
				continue
			}
			if !fenced && !yield(i+1, line) {
				return
			}
		}
	}
}

func checkLinks(root fs.FS, file, doc string) error {
	for n, line := range markdownLines(doc) {
		for _, match := range link.FindAllStringSubmatch(line, -1) {
			label, href := match[1], match[2]
			if strings.Contains(href, "://") || strings.HasPrefix(href, "mailto:") {
				continue
			}
			ref, anchor, _ := strings.Cut(href, "#")
			target := file
			if ref != "" {
				target = path.Join(path.Dir(file), ref)
			}
			if href == "" || strings.HasPrefix(ref, "/") || !fs.ValidPath(target) {
				return fmt.Errorf("%s:%d: invalid local link %q", file, n, href)
			}
			if file == "AGENTS.md" && strings.HasPrefix(target, skills+"/") && target != skills+"/"+label+"/SKILL.md" {
				return fmt.Errorf("%s:%d: skill label %q does not match %s", file, n, label, target)
			}
			if _, err := fs.Stat(root, target); err != nil {
				return fmt.Errorf("%s:%d: %w", file, n, err)
			}
			if anchor != "" {
				data, err := fs.ReadFile(root, target)
				if err != nil {
					return err
				}
				if !hasHeading(string(data), anchor) {
					return fmt.Errorf("%s:%d: missing heading %s", file, n, href)
				}
			}
		}
	}
	return nil
}

func hasHeading(doc, anchor string) bool {
	for _, line := range markdownLines(doc) {
		hashes, title, ok := strings.Cut(line, " ")
		if !ok || len(hashes) < 1 || len(hashes) > 6 || strings.Trim(hashes, "#") != "" {
			continue
		}
		slug := punctuation.ReplaceAllString(strings.ToLower(strings.TrimSpace(title)), "")
		if strings.ReplaceAll(slug, " ", "-") == anchor {
			return true
		}
	}
	return false
}
