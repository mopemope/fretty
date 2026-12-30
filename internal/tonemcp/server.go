// Package tonemcp exposes a bounded subset of MCP over stdio only.
package tonemcp

import (
	"bufio"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"strconv"
	"strings"

	"github.com/mopemope/fretty/internal/toneplan"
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

// Input, shutdown and worker results share one FIFO. A queued cancellation
// or EOF must not lose a select race to a later result.
type event struct {
	line   []byte
	result *toneplan.Result
	commit func() toneplan.Result
	err    error
}

type session struct {
	out                io.Writer
	list               []tool
	options            Options
	listPrefix         []byte
	initialized, ready bool
	active             any
	stage              bool
	events             chan event
	execute            executeFunc
}

// Serve owns the input stream for one host session.
func Serve(in io.ReadCloser, out io.Writer, allowStage bool) error {
	return serve(in, out, allowStage, toneplan.Execute)
}

func serve(in io.ReadCloser, out io.Writer, allowStage bool, execute executeFunc) error {
	return serveOptions(in, out, Options{Stage: allowStage}, execute)
}

type Options struct {
	Stage, DI, Profile, Songs, Guitar bool
	SelectedReference                 bool
	Reference                         *toneplan.Reference
}

func ServeWithOptions(in io.ReadCloser, out io.Writer, opts Options) error {
	return serveOptions(in, out, opts, toneplan.Execute)
}

func serveOptions(in io.ReadCloser, out io.Writer, opts Options, execute executeFunc) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer in.Close()
	defer cancel()
	s := session{out: out, list: sessionTools(opts), options: opts, events: make(chan event, 1), execute: execute}
	go s.read(ctx, in)
	for {
		e := <-s.events
		if e.err != nil {
			return e.err
		}
		if e.result != nil {
			if e.commit != nil {
				*e.result = e.commit()
			}
			if s.stage {
				e.result.Stage()
			}
			if err := s.toolReply(s.active, *e.result); err != nil {
				return err
			}
			s.active = nil
			continue
		}
		if e.line == nil { // Clean EOF.
			return nil
		}
		if err := s.handle(ctx, e.line); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

func (s *session) read(ctx context.Context, in io.Reader) {
	scan := bufio.NewScanner(in)
	scan.Buffer(make([]byte, 4096), maxLine)
	for scan.Scan() {
		select {
		case s.events <- event{line: []byte(scan.Text())}:
		case <-ctx.Done():
			return
		}
	}
	select {
	case s.events <- event{err: scan.Err()}:
	case <-ctx.Done():
	}
}

func (s *session) toolReply(id any, r toneplan.Result) error {
	r = r.CheckReference().CheckDI().CheckEdit().CheckGuitar()
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	result := object{"content": []object{{"type": "text", "text": string(data)}}, "structuredContent": r, "isError": r.Code != "ok"}
	return s.reply(id, "result", result)
}

// Tools and staging permissions are fixed per session. Only the event
// loop writes replies, so the ID suffix can reuse the space after the
// prefix once Write returns. Always encode IDs with the JSON encoder.
func (s *session) replyList(id any) error {
	if s.listPrefix == nil {
		data, err := json.Marshal(object{"tools": s.list}, json.Deterministic(true))
		if err != nil {
			return err
		}
		const start = `{"jsonrpc":"2.0","result":`
		s.listPrefix = make([]byte, 0, len(start)+len(data)+32)
		s.listPrefix = append(s.listPrefix, start...)
		s.listPrefix = append(s.listPrefix, data...)
		s.listPrefix = append(s.listPrefix, `,"id":`...)
	}
	encoded, err := json.Marshal(id)
	if err != nil {
		return err
	}
	line := append(s.listPrefix, encoded...)
	_, err = s.out.Write(append(line, '}', '\n'))
	return err
}

func (s *session) reply(id any, field string, value any) error {
	data, err := json.Marshal(object{"jsonrpc": "2.0", "id": id, field: value}, json.Deterministic(true))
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
		return s.reply(id, "result", object{"protocolVersion": version, "instructions": sessionInstructions(s.options), "capabilities": object{"tools": object{}, "prompts": object{}}, "serverInfo": object{"name": "fretty", "version": "1"}})
	}
	if !s.ready {
		return s.fail(id, -32002, "Not initialized")
	}
	switch req.Method {
	case "prompts/list":
		return s.reply(id, "result", object{"prompts": sessionPrompts(s.options)})
	case "prompts/get":
		var p struct {
			Name      string         `json:"name"`
			Arguments jsontext.Value `json:"arguments"`
			Meta      jsontext.Value `json:"_meta"`
		}
		if json.Unmarshal(req.Params, &p, json.RejectUnknownMembers(true)) != nil ||
			p.Meta != nil && p.Meta.Kind() != '{' {
			return s.fail(id, -32602, "Invalid params")
		}
		for _, prompt := range sessionPrompts(s.options) {
			if prompt.Name == p.Name {
				text, ok := prompt.message(p.Arguments)
				if !ok {
					return s.fail(id, -32602, "Invalid params")
				}
				message := object{"role": "user", "content": object{"type": "text", "text": text}}
				return s.reply(id, "result", object{"description": prompt.Description, "messages": []object{message}})
			}
		}
		return s.fail(id, -32602, "Invalid params")
	case "tools/list":
		return s.replyList(id)
	case "tools/call":
		var p call
		if json.Unmarshal(req.Params, &p, json.RejectUnknownMembers(true)) != nil {
			return s.fail(id, -32602, "Invalid params")
		}
		if p.Args == nil {
			p.Args = jsontext.Value("{}")
		}
		if p.Meta != nil && p.Meta.Kind() != '{' {
			return s.fail(id, -32602, "Invalid params")
		}
		for _, t := range s.list {
			if p.Name != t.Name {
				continue
			}
			if s.active != nil {
				return s.fail(id, -32000, "Busy")
			}
			if len(p.Args) > toneplan.MaxJSON || p.Args.Kind() != '{' {
				return s.toolReply(id, toneplan.InvalidRequest(t.operation))
			}
			s.active, s.stage = id, t.stage
			go func() {
				var r toneplan.Result
				var commit func() toneplan.Result
				if s.options.Songs && strings.HasPrefix(t.operation, "song_") {
					r, commit = toneplan.PrepareSong(ctx, t.operation, p.Args)
				} else if s.options.SelectedReference && t.operation == "reference" {
					r = toneplan.ReferenceStatus(p.Args)
				} else if (s.options.Reference != nil || s.options.SelectedReference) && t.operation == "match_wav" {
					r = s.options.Reference.MatchWAV(ctx, p.Args, s.options.DI)
				} else if t.operation == "recommend" && (s.options.Guitar || s.options.Profile || s.options.DI) {
					r = (toneplan.RankingAccess{DI: s.options.DI, Guitar: s.options.Guitar, Profile: s.options.Profile}).Recommend(ctx, p.Args)
				} else if s.options.Guitar && t.operation == "guitar" {
					r = toneplan.ExecuteGuitar(ctx, p.Args, s.options.DI)
				} else if s.options.Profile && t.operation == "profile" {
					r = toneplan.ExecuteProfile(ctx, p.Args, s.options.DI)
				} else if s.options.DI && (t.operation == "di_analyze" || t.operation == "di_evaluate" || t.operation == "di_match" || t.operation == "feedback") {
					r = toneplan.ExecuteDI(ctx, t.operation, p.Args)
				} else {
					r = s.execute(ctx, t.operation, p.Args)
				}
				select {
				case s.events <- event{result: &r, commit: commit}:
				case <-ctx.Done():
				}
			}()
			return nil
		}
		return s.fail(id, -32602, "Unknown tool")
	default:
		return s.fail(id, -32601, "Method not found")
	}
}
