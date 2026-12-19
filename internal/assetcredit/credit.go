// Package assetcredit verifies local tone import receipts against asset digests.
package assetcredit

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
	"syscall"
)

const MaxJSON = 16 << 10

type State uint8

const (
	Missing State = iota
	Verified
	Invalid
)

type Credit struct {
	Author  string `json:"author,omitempty"`
	Source  string `json:"source,omitempty"`
	License string `json:"license,omitempty"`
}

var label = regexp.MustCompile(`^[\pL\pN ._()+#&,'-]{1,96}$`)
var sensitive = regexp.MustCompile(`(?i)(bearer +|password +|token +|gh[pousr]_|github_pat_|sk-[a-z0-9_-]{12,}|[a-f0-9]{32,})`)
var page = regexp.MustCompile(`^https://(www\.)?tone3000\.com/tones/[a-zA-Z0-9_-]{1,160}$`)

func Clean(s string) string {
	if !label.MatchString(s) || strings.TrimSpace(s) == "" || sensitive.MatchString(s) {
		return ""
	}
	return s
}

type Receipt struct {
	Credit
	SHA  string `json:"sha256"`
	Role string `json:"role,omitempty"`
}

// ValidRole accepts the unset role and the two confirmed cabinet roles.
func ValidRole(role string) bool {
	return role == "" || role == "amp_cab" || role == "amp_head"
}

func (c Credit) Valid() bool {
	return Clean(c.Author) != "" && Clean(c.License) != "" && PublicPage(c.Source)
}
func PublicPage(s string) bool { return page.MatchString(s) && !sensitive.MatchString(s) }

func StrictJSON(data []byte, v any) bool {
	if len(data) > MaxJSON || jsontext.Value(data).Kind() != '{' {
		return false
	}
	// JSON null otherwise silently clears integers, booleans and optional references.
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	for {
		token, err := dec.ReadToken()
		if err == io.EOF {
			break
		}
		if err != nil || token.Kind() == 'n' {
			return false
		}
	}
	if json.Unmarshal(data, v, json.RejectUnknownMembers(true)) != nil {
		return false
	}
	return true
}

// Read returns only the credit of a verified receipt.
func Read(asset, hash string) (Credit, State) {
	r, state := ReadReceipt(asset, hash)
	return r.Credit, state
}

// ReadReceipt returns the whole receipt only when it is bound to hash.
func ReadReceipt(asset, hash string) (Receipt, State) {
	path := asset + ".credit"
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return Receipt{}, Missing
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > MaxJSON {
		return Receipt{}, Invalid
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return Receipt{}, Invalid
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !actual.Mode().IsRegular() || actual.Size() > MaxJSON || !os.SameFile(st, actual) {
		return Receipt{}, Invalid
	}
	var r Receipt
	data, err := io.ReadAll(io.LimitReader(f, MaxJSON+1))
	if err != nil || int64(len(data)) != actual.Size() || !StrictJSON(data, &r) || len(hash) != 64 || r.SHA != hash || !r.Valid() || !ValidRole(r.Role) {
		return Receipt{}, Invalid
	}
	return r, Verified
}
