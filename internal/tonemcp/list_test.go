package tonemcp

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"reflect"
	"testing"
)

func BenchmarkToolsList(b *testing.B) {
	for _, stage := range []bool{false, true} {
		name := "read"
		if stage {
			name = "stage"
		}
		b.Run(name, func(b *testing.B) {
			s := session{ready: true, out: io.Discard, list: tools(stage)}
			line := []byte(listLine)
			b.ReportAllocs()
			for b.Loop() {
				if err := s.handle(b.Context(), line); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestRepeatedToolsList(t *testing.T) {
	for _, stage := range []bool{true, false} {
		var out bytes.Buffer
		s := session{ready: true, out: &out, list: tools(stage)}
		for _, id := range []string{"7", `"new\\id\n\""`, `"long-request-id-that-will-exceed-spare-capacity"`, "-1"} {
			out.Reset()
			line := []byte(`{"jsonrpc":"2.0","method":"tools/list","id":` + id + "}")
			if err := s.handle(t.Context(), line); err != nil {
				t.Fatal(err)
			}
			var actual, expected object
			want := object{"jsonrpc": "2.0", "id": requestID([]byte(id)), "result": object{"tools": tools(stage)}}
			data, err := json.Marshal(want)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Count(out.Bytes(), []byte{'\n'}) != 1 || json.Unmarshal(data, &expected) != nil || json.Unmarshal(out.Bytes(), &actual) != nil || !reflect.DeepEqual(expected, actual) {
				t.Fatalf("unexpected list for stage=%t id=%s", stage, id)
			}
		}
	}
}
