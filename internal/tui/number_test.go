package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestNumericInputRange(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	showKeys(&p, tea.KeyF5, tea.KeyDown, tea.KeyDown, '=')
	panelView(t, p, "Delay 1–1500 ms · Now 350")
	before := p.stageSettings()
	showKeys(&p, '9', '9', '9', '9', tea.KeyEnter)
	panelView(t, p, "9999", "Enter 1–1500 ms", "Enter Apply")
	if p.stageSettings() != before || p.ampUnsaved() {
		t.Fatal("out of range input changed the sound")
	}
	showKeys(&p, tea.KeyBackspace)
	if p.number.text != "999" || p.number.hint != "" {
		t.Fatal("could not correct the invalid value in place")
	}
	showKeys(&p, tea.KeyEsc, '=', '1', '.', '5', tea.KeyEnter)
	panelView(t, p, "Whole numbers only")
	showKeys(&p, tea.KeyEsc)
	for _, value := range []string{"1", "1500"} {
		if err := p.applyNumber(value, 0); err != "" {
			t.Fatal(value, err)
		}
	}
	showKeys(&p, tea.KeyUp, tea.KeyRight, tea.KeyDown, '=')
	if p.number != nil || p.stageSettings().FX.Delay.Sync == "" {
		t.Fatal("opened time entry while synced")
	}
}

func TestNumericMixFineStepToLimit(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	p.page, p.field = delayPage, 4
	for _, tc := range []struct {
		value string
		key   rune
		want  float32
	}{{"99.9", tea.KeyRight, 1}, {"0.1", tea.KeyLeft, 0}} {
		if err := p.applyNumber(tc.value, 0); err != "" {
			t.Fatal(err)
		}
		commandKey(&p, tc.key)
		if got := p.stageSettings().FX.Delay.Mix; got != tc.want {
			t.Fatalf("fine step from %s%% gave %v, want %v (%s)", tc.value, got, tc.want, p.editNotice)
		}
	}
}

func TestNumericBounds(t *testing.T) {
	for _, tc := range []struct {
		page, field int
		want        string
	}{
		{1, 1, "-60–12 dB"}, {1, 3, "0–100 %"}, {2, 1, "-100–0 dB"},
		{2, 3, "1–2000 ms"}, {3, 3, "20–20000 Hz"}, {3, 5, "0.2–10"},
		{4, 1, "-15–15 dB"}, {delayPage, 3, "0–95 %"},
		{compressorPage, 1, "-60–0 dB"}, {compressorPage, 4, "10–2000 ms"},
		{chorusPage, 1, "0.1–5 Hz"}, {chorusPage, 4, "0–100 %"},
	} {
		e := editor{page: tc.page, field: tc.field}
		f := e.editNumber(&dsp.Edit{})
		if _, label := f.rangeLabel(); label != tc.want {
			t.Errorf("page %d field %d: %q", tc.page, tc.field, label)
		}
	}
	p := newDemo()
	p.page, p.field = delayPage, 3
	if err := p.applyNumber("95.000001", 0); err != "Enter 0–95 %" {
		t.Fatal("rounded invalid feedback", err)
	}
	if err := p.applyNumber("94.5", 0); err != "" || p.stageSettings().FX.Delay.Feedback != .945 {
		t.Fatal("valid fractional feedback", err)
	}
}
