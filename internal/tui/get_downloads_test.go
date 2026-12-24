package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func downloadsDir(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dl := filepath.Join(t.TempDir(), "dl")
	if err := os.Mkdir(dl, 0700); err != nil {
		t.Fatal(err)
	}
	age := time.Now()
	for name, data := range files {
		path := filepath.Join(dl, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if name == "broken.nam" {
			age = age.Add(-time.Hour)
			os.Chtimes(path, age, age)
		}
	}
	return dl
}

func openGetNAM(t *testing.T, p *panel) {
	t.Helper()
	deliverAmp(t, p, sendLibrary(p, 'o'))
	for range 2 {
		if cmd := sendLibrary(p, tea.KeyTab); cmd != nil {
			deliverAmp(t, p, cmd)
		}
	}
}

func TestGetNAMDownloads(t *testing.T) {
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	dl := downloadsDir(t, map[string][]byte{"synthetic.nam": data, "broken.nam": []byte("{")})
	for _, size := range [][2]int{{38, 10}, {80, 24}} {
		p := ampPanel(t.TempDir())
		p.amp.DownloadDir = dl
		p.width, p.height = size[0], size[1]
		openGetNAM(t, &p)
		panelView(t, p, "[Get NAM]", "› synthetic.nam")
		if size[0] == 80 {
			panelView(t, p, "tone3000.com", "broken.nam", "Open local .nam", "Enter Try muted  F5 Rescan", "After trial: o then k to keep")
		}
		deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
		if p.amp.Next == nil || p.amp.Next.Audition.Path != filepath.Join(dl, "synthetic.nam") || !p.muted {
			t.Fatalf("%v: %+v", size, p.amp.Next)
		}
	}

	p := ampPanel(t.TempDir())
	p.amp.DownloadDir = dl
	openGetNAM(t, &p)
	sendLibrary(&p, tea.KeyDown)
	panelView(t, p, "› broken.nam")
	cmd := sendLibrary(&p, tea.KeyEnter)
	deliverAmp(t, &p, cmd)
	if p.amp.Next != nil || p.chooser == nil || p.chooser.status == "" {
		t.Fatalf("broken load: %+v", p.amp.Next)
	}
	panelView(t, p, "[Get NAM]", "broken.nam")
}

func TestGetNAMDownloadsRescan(t *testing.T) {
	dl := downloadsDir(t, map[string][]byte{"a.nam": []byte("{")})
	p := ampPanel(t.TempDir())
	p.amp.DownloadDir = dl
	p.width, p.height = 80, 24
	openGetNAM(t, &p)
	panelView(t, p, "a.nam")
	if err := os.WriteFile(filepath.Join(dl, "b.nam"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyF5))
	panelView(t, p, "[Get NAM]", "a.nam", "b.nam")
}

func TestGetNAMZipOnly(t *testing.T) {
	dl := downloadsDir(t, map[string][]byte{"x.zip": []byte("PK")})
	p := ampPanel(t.TempDir())
	p.amp.DownloadDir = dl
	openGetNAM(t, &p)
	panelView(t, p, "Unzip first", "Open local .nam")
}

func TestGetNAMDownloadMissing(t *testing.T) {
	for _, dir := range []string{filepath.Join(t.TempDir(), "gone"), ""} {
		p := ampPanel(t.TempDir())
		p.amp.DownloadDir = dir
		openGetNAM(t, &p)
		panelView(t, p, "Download folder unavailable", "Open local .nam")
		if view := p.View().Content; strings.Contains(view, "Unzip") {
			t.Fatal(view)
		}
		sendLibrary(&p, tea.KeyEnter)
		if p.chooser == nil || p.chooser.editing != "Path" {
			t.Fatal("path field not opened for", dir)
		}
	}
}

func TestGetNAMHiddenRows(t *testing.T) {
	p := ampPanel(t.TempDir())
	p.amp.DownloadDir = downloadsDir(t, map[string][]byte{"hidden.nam": []byte("{")})
	openGetNAM(t, &p)
	cmd := sendLibrary(&p, tea.KeyF5)
	if sendLibrary(&p, tea.KeyEnter) != nil || p.chooser.editing != "" {
		t.Fatal("Enter opened path while scanning")
	}
	deliverAmp(t, &p, cmd)
	p.amp.tone3000Fixture = &tone3000Fixture{}
	if sendLibrary(&p, tea.KeyEnter) != nil || p.chooser.editing != "Path" {
		t.Fatal("loaded hidden download")
	}
}

func TestGetNAMBrokenMatchesPath(t *testing.T) {
	dir := t.TempDir()
	testCapture(t, dir)
	dl := downloadsDir(t, map[string][]byte{"broken.nam": []byte("{")})
	try := func(manual bool) string {
		p := ampPanel(dir)
		p.amp.DownloadDir = dl
		p.mute(false)
		openGetNAM(t, &p)
		if manual {
			sendLibrary(&p, 'm')
			sendLibrary(&p, tea.KeyEnd)
			sendLibrary(&p, tea.KeyEnter)
			applyPackMessage(&p, tea.PasteMsg{Content: filepath.Join(dl, "broken.nam")})
		}
		deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
		if !p.muted || p.amp.Next != nil || p.chooser.status == "" {
			t.Fatal(p.View().Content)
		}
		return p.chooser.status
	}
	if got, want := try(false), try(true); got != want {
		t.Fatalf("download %q, manual %q", got, want)
	}
}

func TestToneSelectionIdentity(t *testing.T) {
	stem := strings.Repeat("春のライブ用アンプ", 5)
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	dir := downloadsDir(t, map[string][]byte{stem + "Clean.nam": data, stem + "Drive.nam": data})
	if err := os.Chtimes(filepath.Join(dir, stem+"Drive.nam"), time.Unix(1, 0), time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	for _, w := range []int{38, 80} {
		for _, dl := range []bool{true, false} {
			p := dirtyAmp(t)
			p.width = w
			p.amp.Dir = dir
			p.amp.DownloadDir = dir
			if dl {
				openGetNAM(t, &p)
			} else {
				deliverAmp(t, &p, sendLibrary(&p, 'o'))
			}
			panelView(t, p, "Clean.nam", "Drive.nam")
			sendLibrary(&p, tea.KeyDown)
			if dl {
				deliverAmp(t, &p, sendLibrary(&p, tea.KeyF5))
			}
			sendLibrary(&p, tea.KeyEnter)
			panelView(t, p, "#2 ", "Drive.nam?")
			sendLibrary(&p, tea.KeyEsc)
			if dl {
				cmd := sendLibrary(&p, tea.KeyF5)
				msg := cmd().(downloadResult)
				msg.downloads = msg.downloads[:1]
				applyPackMessage(&p, msg)
				panelView(t, p, "Select again")
				if sendLibrary(&p, tea.KeyEnter) != nil || p.confirm != nil || p.chooser.editing != "" {
					t.Fatal("implicit replacement")
				}
				sendLibrary(&p, tea.KeyDown)
				sendLibrary(&p, tea.KeyEnter)
				panelView(t, p, "Clean.nam?")
			}
		}
	}
}

func TestLoadPromptSameBasename(t *testing.T) {
	p := dirtyAmp(t)
	p.amp.Dir = t.TempDir()
	for _, folder := range []string{"one", "two"} {
		d := filepath.Join(p.amp.Dir, folder)
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
		testCapture(t, d)
	}
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	sendLibrary(&p, tea.KeyEnter)
	panelView(t, p, " · one?")
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, tea.KeyDown)
	sendLibrary(&p, tea.KeyEnter)
	panelView(t, p, " · two?")
}

func TestDownloadLabelCollision(t *testing.T) {
	p := dirtyAmp(t)
	p.amp.DownloadDir = downloadsDir(t, map[string][]byte{"a\tb.nam": {}, "a�b.nam": {}})
	openGetNAM(t, &p)
	panelView(t, p, "#1 a�b.nam", "#2 a�b.nam")
	sendLibrary(&p, tea.KeyDown)
	sendLibrary(&p, tea.KeyEnter)
	panelView(t, p, "Load #2 a�b.nam?")
}
