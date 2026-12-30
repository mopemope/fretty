package toneplan

import (
	"crypto/rand"
	"errors"
	"os"
	"slices"
	"strings"
	"syscall"

	"github.com/mopemope/fretty/internal/privatedata"
	"github.com/mopemope/fretty/internal/recording"
)

// Guitar describes the player's instrument, separate from Target.Pickup
// (the reference sound). Names are labels only, never filenames or instructions.
type Guitar struct {
	Name     string `json:"name"`
	Pickup   string `json:"pickup,omitempty"`
	Position string `json:"position,omitempty"`
	Output   string `json:"output,omitempty"`
	Tone     string `json:"tone,omitempty"`
}

func (g Guitar) Valid() bool {
	return g.Name != "" && !strings.HasPrefix(g.Name, "-") && clean(g.Name) == g.Name && strings.TrimSpace(g.Name) == g.Name &&
		slices.Contains([]string{"", "single", "humbucker", "p90"}, g.Pickup) &&
		slices.Contains([]string{"", "neck", "middle", "bridge"}, g.Position) &&
		slices.Contains([]string{"", "low", "normal", "high"}, g.Output) &&
		slices.Contains([]string{"", "bright", "balanced", "dark"}, g.Tone)
}

const maxGuitars = 24

type guitarBook struct {
	Guitars []Guitar `json:"guitars"`
	Active  string   `json:"active,omitempty"`
	ID      string   `json:"guitar_id,omitempty"`
}

func (b guitarBook) find(name string) int {
	return slices.IndexFunc(b.Guitars, func(g Guitar) bool { return g.Name == name })
}

func (b guitarBook) valid() bool {
	if b.Guitars == nil || len(b.Guitars) > maxGuitars {
		return false
	}
	for i, g := range b.Guitars {
		if !g.Valid() || b.find(g.Name) != i {
			return false
		}
	}
	if b.Active == "" {
		return b.ID == ""
	}
	return b.find(b.Active) >= 0 && recording.ValidSelectionID(b.ID)
}

var guitarUnavailable = errors.New("Cannot access private guitar storage. Check permissions or retry.")
var guitarMissing = errors.New("No guitar with that name. Check fretty guitar list.")

// Keep the lock across the read and atomic replacement, as in song storage.
// Readers never create a directory and only see complete snapshots.
func guitars(update func(*guitarBook) error) (guitarBook, error) {
	var b guitarBook
	path, err := privatedata.Path("guitars")
	if err != nil {
		return b, guitarUnavailable
	}
	root, err := privatedata.Open(path, update != nil)
	if update == nil && errors.Is(err, os.ErrNotExist) {
		return b, nil
	}
	if err != nil {
		return b, guitarUnavailable
	}
	defer root.Close()
	var lock *os.File
	if update != nil {
		lock, err = root.Open(".")
		if err != nil {
			return b, guitarUnavailable
		}
		defer lock.Close()
		if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
			return b, guitarUnavailable
		}
	}
	if _, err := readSelection(root, &b); err == refNone {
		b.Guitars = []Guitar{}
	} else if err != nil || !b.valid() {
		return guitarBook{}, guitarUnavailable
	}
	if update != nil {
		if err := update(&b); err != nil {
			return guitarBook{}, err
		}
		if !b.valid() || writeSelection(root, b) != nil {
			return guitarBook{}, guitarUnavailable
		}
		if err := lock.Sync(); err != nil {
			return guitarBook{}, errors.New("The guitar change is visible but may not survive a crash. Check fretty guitar list before retrying.")
		}
	}
	return b, nil
}

func ListGuitars() ([]Guitar, string, error) {
	b, err := guitars(nil)
	return b.Guitars, b.Active, err
}

// ChangeGuitar is local CLI only. A new ID invalidates outstanding proposals
// even when the same model is reselected with different pickup settings.
func ChangeGuitar(action string, g Guitar) error {
	_, err := guitars(func(b *guitarBook) error {
		i := b.find(g.Name)
		switch action {
		case "set":
			if !g.Valid() {
				return Invalid
			}
			if i >= 0 {
				b.Guitars[i] = g
			} else {
				if len(b.Guitars) >= maxGuitars {
					return errors.New("Guitar list full. Remove a guitar first.")
				}
				b.Guitars = append(b.Guitars, g)
			}
		case "use":
			if i < 0 {
				return guitarMissing
			}
		case "remove":
			if i < 0 {
				return guitarMissing
			}
			b.Guitars = slices.Delete(b.Guitars, i, i+1)
			if g.Name != b.Active {
				return nil
			}
			fallthrough
		case "off":
			b.Active, b.ID = "", ""
			return nil
		default:
			return Invalid
		}
		b.Active, b.ID = g.Name, rand.Text()
		return nil
	})
	return err
}
