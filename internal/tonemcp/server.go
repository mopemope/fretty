// Package tonemcp exposes a bounded subset of MCP over stdio only.
package tonemcp

import (
	"bufio"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"strconv"

	"github.com/mopemope/fretty.go/internal/toneplan"
)

const maxLine = 32 << 10

type request struct {
	Version string         `json:"jsonrpc"`
	ID      jsontext.Value `json:"id"`
	Method  string         `json:"method"`
	Params  jsontext.Value `json:"params"`
}
type call struct {
	Name string         `json:"name"`
	Args jsontext.Value `json:"arguments"`
	Meta jsontext.Value `json:"_meta"`
}

type executeFunc func(context.Context, string, []byte) toneplan.Result

type session struct {
	out                io.Writer
	list               []tool
	initialized, ready bool
	active             any
	stage              bool
	done               chan toneplan.Result
	execute            executeFunc
}

// Serve owns the input stream for one host session.
func Serve(in io.ReadCloser, out io.Writer, allowStage bool) error {
	return serve(in, out, allowStage, toneplan.Execute)
}

func serve(in io.ReadCloser, out io.Writer, allowStage bool, execute executeFunc) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer in.Close()
	defer cancel()
	lines := make(chan []byte)
	scan := bufio.NewScanner(in)
	scan.Buffer(make([]byte, 4096), maxLine)
	go func() {
		defer close(lines)
		for scan.Scan() {
			select {
			case lines <- []byte(scan.Text()):
			case <-ctx.Done():
				return
			}
		}
	}()
	s := session{out: out, list: tools(allowStage), done: make(chan toneplan.Result, 1), execute: execute}
	// A single writer orders publication and replies with respect to cancellation.
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				return scan.Err()
			}
			if err := s.handle(ctx, line); err != nil {
				if err == io.EOF {
					return nil
				}
				return err
			}
		case r := <-s.done:
			if s.stage {
				r.Stage()
			}
			data, err := json.Marshal(r)
			if err != nil {
				return err
			}
			result := object{"content": []object{{"type": "text", "text": string(data)}}, "structuredContent": r, "isError": r.Code != "ok"}
			if err := s.reply(s.active, "result", result); err != nil {
				return err
			}
			s.active = nil
		}
	}
}

func (s *session) reply(id any, field string, value any) error {
	data, err := json.Marshal(object{"jsonrpc": "2.0", "id": id, field: value})
	if err != nil {
		return err
	}
	_, err = s.out.Write(append(data, '\n'))
	return err
}
func (s *session) fail(id any, code int, message string) error {
	return s.reply(id, "error", object{"code": code, "message": message})
}

func requestID(v jsontext.Value) any {
	if len(v) == 0 || len(v) > 256 {
		return nil
	}
	if v[0] == '"' {
		var id string
		if json.Unmarshal(v, &id) == nil {
			return id
		}
	}
	if n, err := strconv.ParseInt(string(v), 10, 64); err == nil {
		return n
	}
	return nil
}

func (s *session) handle(ctx context.Context, line []byte) error {
	var req request
	if !jsontext.Value(line).IsValid() {
		return s.fail(nil, -32700, "Parse error")
	}
	if json.Unmarshal(line, &req, json.RejectUnknownMembers(true)) != nil || req.Version != "2.0" || req.Method == "" {
		return s.fail(nil, -32600, "Invalid Request")
	}
	if req.Params != nil && req.Params.Kind() != '{' {
		if req.ID == nil {
			return nil
		}
		return s.fail(requestID(req.ID), -32602, "Invalid params")
	}
	if req.ID == nil {
		switch req.Method {
		case "notifications/initialized":
			s.ready = s.initialized
		case "notifications/cancelled":
			var p struct {
				ID jsontext.Value `json:"requestId"`
			}
			if s.active != nil && json.Unmarshal(req.Params, &p) == nil && requestID(p.ID) == s.active {
				return io.EOF
			}
		}
		return nil
	}
	id := requestID(req.ID)
	if id == nil {
		return s.fail(nil, -32600, "Invalid Request")
	}
	if req.Method == "ping" {
		return s.reply(id, "result", object{})
	}
	if req.Method == "initialize" {
		if s.initialized {
			return s.fail(id, -32600, "Already initialized")
		}
		var init struct {
			Version      string         `json:"protocolVersion"`
			Capabilities jsontext.Value `json:"capabilities"`
			Client       struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"clientInfo"`
		}
		if json.Unmarshal(req.Params, &init) != nil || init.Version == "" || init.Capabilities.Kind() != '{' || init.Client.Name == "" || init.Client.Version == "" {
			return s.fail(id, -32602, "Invalid params")
		}
		version := "2025-11-25"
		if init.Version == "2025-06-18" {
			version = init.Version
		}
		s.initialized = true
		return s.reply(id, "result", object{"protocolVersion": version, "capabilities": object{"tools": object{}}, "serverInfo": object{"name": "fretty", "version": "1"}})
	}
	if !s.ready {
		return s.fail(id, -32002, "Not initialized")
	}
	switch req.Method {
	case "tools/list":
		return s.reply(id, "result", object{"tools": s.list})
	case "tools/call":
		var p call
		if json.Unmarshal(req.Params, &p, json.RejectUnknownMembers(true)) != nil {
			return s.fail(id, -32602, "Invalid params")
		}
		if p.Args == nil {
			p.Args = jsontext.Value("{}")
		}
		if len(p.Args) > toneplan.MaxJSON || p.Args.Kind() != '{' || p.Meta != nil && p.Meta.Kind() != '{' {
			return s.fail(id, -32602, "Invalid params")
		}
		for _, t := range s.list {
			if p.Name != t.Name {
				continue
			}
			if s.active != nil {
				return s.fail(id, -32000, "Busy")
			}
			s.active, s.stage = id, t.stage
			go func() { s.done <- s.execute(ctx, t.operation, p.Args) }()
			return nil
		}
		return s.fail(id, -32602, "Unknown tool")
	default:
		return s.fail(id, -32601, "Method not found")
	}
}
