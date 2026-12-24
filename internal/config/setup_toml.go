package config

import (
	"bytes"
	"errors"
	"slices"
	"strconv"

	"github.com/pelletier/go-toml/v2/unstable"
)

// editSetupDevices works on a validated schema 1 document. Only audio has
// nested keys. Use the original value spans so comments, omitted defaults,
// relative paths and the spelling of untouched values survive the edit.
func editSetupDevices(source []byte, old, next Audio) ([]byte, error) {
	changes := make(map[string]string)
	if next.InputDevice != old.InputDevice {
		changes["input_device"] = strconv.Quote(next.InputDevice)
	}
	if next.OutputDevice != old.OutputDevice {
		changes["output_device"] = strconv.Quote(next.OutputDevice)
	}
	if next.InputChannel != old.InputChannel {
		changes["input_channel"] = strconv.Itoa(next.InputChannel)
	}

	var out bytes.Buffer
	var offset uint32
	var inline, dotted bool
	var insert int
	replace := func(kv *unstable.Node) {
		keys := kv.Key()
		var key string
		for keys.Next() {
			key = string(keys.Node().Data)
		}
		value, ok := changes[key]
		if !ok {
			return
		}
		r := kv.Value().Raw
		out.Write(source[offset:r.Offset])
		out.WriteString(value)
		offset = r.Offset + r.Length
		delete(changes, key)
	}
	var parser unstable.Parser
	parser.Reset(source)
	for parser.NextExpression() {
		e := parser.Expression()
		if e.Kind != unstable.KeyValue {
			continue
		}
		if e.Value().Kind == unstable.InlineTable {
			inline = true
			insert = int(e.Value().Raw.Offset) + 1
			fields := e.Value().Children()
			for fields.Next() {
				replace(fields.Node())
			}
			continue
		}
		keys := e.Key()
		if keys.Next() && !keys.IsLast() {
			dotted = true
		}
		replace(e)
	}
	if parser.Error() != nil {
		return nil, errors.New("Could not parse setup configuration")
	}
	out.Write(source[offset:])
	data := out.Bytes()
	// input_channel is optional in TOML. Only add it for a non-default choice.
	if channel, ok := changes["input_channel"]; ok {
		line := "input_channel = " + channel
		if inline {
			return slices.Insert(data, insert, []byte(line+", ")...), nil
		}
		if dotted {
			line = "audio." + line
		}
		newline := "\n"
		if bytes.Contains(source, []byte("\r\n")) {
			newline = "\r\n"
		}
		if !bytes.HasSuffix(data, []byte("\n")) {
			out.WriteString(newline)
		}
		out.WriteString(line + newline)
	}
	return out.Bytes(), nil
}
