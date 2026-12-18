package tone3000

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"time"

	"github.com/mopemope/fretty.go/internal/dsp"
)

var (
	errChanged = errors.New("tone or model changed since selection")
	errDigest  = errors.New("model SHA256 mismatch")
	errFormat  = errors.New("invalid or unsupported model")
)

// A verified download is owned by the caller. It contains no session,
// model URL or filesystem path. Nothing is published to a Rig or library.
type download struct {
	source       tone
	modelID      int64
	name         string
	architecture string
	sha256       string
	data         []byte
}

// Keep the model bytes and source metadata out of diagnostic formatting.
func (download) Format(w fmt.State, _ rune) { io.WriteString(w, "[verified download]") }

// downloadChosen consumes one explicit confirmation. The view owner serializes
// calls, as for loadPage. After a failure a new choice is required.
func (v *toneView) downloadChosen(ctx context.Context, id int64, expected string) (*download, error) {
	if v.pendingReplacement {
		return nil, errReplacement
	}
	chosen := v.chosen
	if id <= 0 || chosen.ID != id || chosen.ToneID != v.detail.ID {
		return nil, errRequest
	}
	v.chosen = model{}

	// The mock caller pins the exact fixture bytes independently of the API.
	// content_hash identifies weights or samples, not the downloaded file.
	var pin [sha256.Size]byte
	if len(expected) != hex.EncodedLen(len(pin)) {
		return nil, errRequest
	}
	if _, err := hex.Decode(pin[:], []byte(expected)); err != nil {
		return nil, errRequest
	}

	current, err := v.session.details(ctx)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(current.detail, v.detail) {
		return nil, errChanged
	}
	var fresh struct {
		model
		Error jsontext.Value `json:"error"`
		URL   string         `json:"model_url"`
	}
	key := strconv.FormatInt(id, 10)
	if err := v.session.get(ctx, "models/"+key, &fresh); err != nil {
		return nil, err
	}
	if fresh.Error != nil || fresh.ID != id || fresh.ToneID != chosen.ToneID ||
		fresh.Name != chosen.Name || !fresh.matchesArchitecture(v.architecture) ||
		(chosen.ContentHash != "" && fresh.ContentHash != chosen.ContentHash) {
		return nil, errChanged
	}
	// This exact per-ID route belongs to the test server, not a production API.
	path := "/files/" + key
	if fresh.URL != v.session.origin+path {
		return nil, errResponse
	}

	limit := int64(16 << 20)
	if v.detail.Format == "ir" {
		limit = 1 << 20
	}
	data, err := v.session.read(ctx, path, limit)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	if sum != pin {
		return nil, errDigest
	}
	switch v.detail.Format {
	case "nam":
		_, err = dsp.NewNAM(data)
	case "ir":
		err = (dsp.Block{Kind: "ir"}).ValidateIR(data)
	default:
		return nil, errFormat
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if !time.Now().Before(v.session.expiresAt) {
		return nil, errUnauthorized
	}
	if err != nil {
		return nil, errFormat
	}
	return &download{
		source: current.detail, modelID: id, name: chosen.Name,
		architecture: v.architecture, sha256: hex.EncodeToString(sum[:]), data: data,
	}, nil
}
