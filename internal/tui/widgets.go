package tui

import (
	"fmt"
	"io"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Different layouts can send the same symbol with different base keys.
// Match only command punctuation. Text inputs still get the original event.
func shortcut(msg tea.KeyPressMsg) string {
	if msg.Mod & ^tea.ModShift == 0 {
		switch msg.Text {
		case "=", "+", "?", ":", "{", "}":
			return msg.Text
		case "":
			if msg.Mod == tea.ModShift && (msg.Code == '/' || msg.Code == '?') {
				return "?"
			}
			if msg.Mod == tea.ModShift && msg.Code == '=' {
				return "+"
			}
		}
	}
	return msg.Keystroke()
}

// Items are the parent's filtered snapshot. Never resolve a selection by label.
type rowID[T any] struct{ value T }

func (rowID[T]) FilterValue() string { return "" }

type rowDelegate[T any] struct {
	label    func(T, int) string
	selected bool
}

func (rowDelegate[T]) Height() int { return 1 }

func (rowDelegate[T]) Spacing() int { return 0 }

func (rowDelegate[T]) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

func (d rowDelegate[T]) Render(w io.Writer, m list.Model, i int, item list.Item) {
	mark := "  "
	if d.selected && i == m.Index() {
		mark = "› "
	}
	fmt.Fprint(w, mark, ansi.Truncate(d.label(item.(rowID[T]).value, m.Width()-2), m.Width()-2, "…"))
}

type rows[T any] struct{ base *list.Model }

func (r *rows[T]) reset(ids []T) {
	if len(ids) == 0 {
		r.base = nil
		return
	}
	items := make([]list.Item, len(ids))
	for i, id := range ids {
		items[i] = rowID[T]{id}
	}
	m := list.New(items, rowDelegate[T]{}, 36, 1)
	m.DisableQuitKeybindings()
	m.SetFilteringEnabled(false)
	m.SetShowTitle(false)
	m.SetShowFilter(false)
	m.SetShowStatusBar(false)
	m.SetShowPagination(false)
	m.SetShowHelp(false)
	r.base = &m
}

// Size and select a copy so rendering never changes the parent cursor.
func (r rows[T]) model(cursor, width, height int, label func(T, int) string) list.Model {
	m := *r.base
	m.SetDelegate(rowDelegate[T]{label, cursor >= 0})
	m.SetSize(width, height)
	m.Select(max(0, cursor))
	return m
}

func (r rows[T]) lines(cursor, width, height int, label func(T, int) string) []string {
	if height <= 0 {
		return nil
	}
	if r.base == nil {
		return make([]string, height)
	}
	m := r.model(cursor, width, height, label)
	return strings.Split(m.View(), "\n")
}

// Only forward navigation events. The panel owns transport and cancellation.
func (r rows[T]) move(msg tea.KeyPressMsg, cursor, page int) int {
	if cursor < 0 || r.base == nil {
		return 0
	}
	// Library pages move by a full window, including partial first/last steps.
	if k := msg.Keystroke(); k == "pgup" || k == "pgdown" {
		return scrollTop(k, cursor, page, len(r.base.Items())-1)
	}
	m := r.model(cursor, 36, page, nil)
	msg.Text = "" // Bubbles matches String(), while the parent uses Keystroke().
	m, _ = m.Update(msg)
	return m.Index()
}

func binding(keys, desc string) key.Binding {
	return key.NewBinding(key.WithKeys(strings.ToLower(keys)), key.WithHelp(keys, desc))
}

func shortHelp(bindings ...key.Binding) string {
	h := help.New()
	h.Styles = help.Styles{}
	h.ShortSeparator = "  "
	return h.ShortHelpView(bindings)
}

// History can replace the whole value between events. Preserve the cursor
// during normal edits and keep the byte limit independent of rune width.
type fieldInput struct{ model textinput.Model }

// Scene, song and Practice section names share a byte limit. Reject a
// paste as a unit and explain why the field didn't change.
func (f *fieldInput) editName(value string, msg tea.Msg) (string, string) {
	const limit = 96
	var text string
	switch e := msg.(type) {
	case tea.PasteMsg:
		text = e.Content
	case tea.KeyPressMsg:
		text = e.Text
	}
	if len(value)+len(text) > limit {
		return value, "Name too long · max 96 bytes"
	}
	if strings.IndexFunc(text, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return value, "Use a single printable line"
	}
	return f.edit(value, msg, limit), ""
}

func (f *fieldInput) edit(value string, msg tea.Msg, limit int) string {
	if !f.model.Focused() {
		f.model = textinput.New()
		f.model.KeyMap.Paste.SetEnabled(false) // accept terminal paste only
		f.model.Focus()
	}
	if f.model.Value() != value {
		f.model.SetValue(value)
		f.model.CursorEnd()
	}
	switch e := msg.(type) {
	case tea.KeyPressMsg:
		if !unicode.IsPrint(e.Code) && e.Code != 0 && e.Code != tea.KeyExtended {
			e.Text = ""
			msg = e
		}
		if len(e.Text)+len(value) > limit {
			return value
		}
	case tea.PasteMsg:
		if len(e.Content)+len(value) > limit || strings.IndexFunc(e.Content, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
			return value
		}
	}
	f.model, _ = f.model.Update(msg)
	return f.model.Value()
}

func (f fieldInput) view(value string, w int) string {
	runes := []rune(value)
	pos := len(runes)
	if f.model.Value() == value {
		pos = f.model.Position()
	}
	left := string(runes[:pos])
	if excess := ansi.StringWidth(left) - w + 1; excess > 0 {
		left = ansi.TruncateLeft(left, excess, "")
		if ansi.StringWidth(left) >= w {
			left = ansi.TruncateLeft(left, 2, "")
		}
	}
	return ansi.Truncate(left+"▏"+string(runes[pos:]), w, "")
}
