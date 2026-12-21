// Package lsp implements templatic's language server for .templc and plain
// .templ files.
package lsp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	ahparse "github.com/a-h/parse"
	parser "github.com/a-h/templ/parser/v2"

	"github.com/nkapatos/templatic/internal/templcsyntax"
)

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcNotification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type lspRange struct {
	Start position `json:"start"`
	End   position `json:"end"`
}

type diagnostic struct {
	Range    lspRange `json:"range"`
	Severity int      `json:"severity"`
	Source   string   `json:"source"`
	Message  string   `json:"message"`
}

type completionItem struct {
	Label      string `json:"label"`
	Kind       int    `json:"kind"`
	Detail     string `json:"detail,omitempty"`
	InsertText string `json:"insertText,omitempty"`
}

type documentSymbol struct {
	Name           string   `json:"name"`
	Kind           int      `json:"kind"`
	Range          lspRange `json:"range"`
	SelectionRange lspRange `json:"selectionRange"`
	Detail         string   `json:"detail,omitempty"`
}

type server struct {
	in   *bufio.Reader
	out  io.Writer
	docs map[string]string
}

// Run serves LSP over in/out until the client sends exit or closes the stream.
func Run(in io.Reader, out io.Writer) error {
	s := &server{in: bufio.NewReader(in), out: out, docs: map[string]string{}}
	for {
		msg, err := readMessage(s.in)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if msg.Method == "exit" {
			return nil
		}
		if err := s.handle(msg); err != nil {
			return err
		}
	}
}

func readMessage(r *bufio.Reader) (rpcMessage, error) {
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return rpcMessage{}, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if k, v, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "Content-Length") {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil {
				return rpcMessage{}, fmt.Errorf("bad Content-Length: %w", err)
			}
			length = n
		}
	}
	if length < 0 {
		return rpcMessage{}, errors.New("missing Content-Length")
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return rpcMessage{}, err
	}
	var msg rpcMessage
	if err := json.Unmarshal(buf, &msg); err != nil {
		return rpcMessage{}, err
	}
	return msg, nil
}

func (s *server) send(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(s.out, "Content-Length: %d\r\n\r\n", len(data)); err != nil {
		return err
	}
	_, err = s.out.Write(data)
	return err
}

func (s *server) respond(id json.RawMessage, result any) error {
	return s.send(rpcResponse{JSONRPC: "2.0", ID: id, Result: result})
}

func (s *server) notify(method string, params any) error {
	return s.send(rpcNotification{JSONRPC: "2.0", Method: method, Params: params})
}

func (s *server) handle(msg rpcMessage) error {
	switch msg.Method {
	case "initialize":
		return s.respond(msg.ID, map[string]any{
			"capabilities": map[string]any{
				"textDocumentSync":       1,
				"completionProvider":     map[string]any{"triggerCharacters": []string{":", "\"", "'", "="}},
				"hoverProvider":          true,
				"documentSymbolProvider": true,
			},
			"serverInfo": map[string]any{"name": "templatic-lsp", "version": "0.1"},
		})
	case "shutdown":
		if msg.ID != nil {
			return s.respond(msg.ID, nil)
		}
		return nil
	case "textDocument/didOpen":
		var p struct {
			TextDocument struct {
				URI  string `json:"uri"`
				Text string `json:"text"`
			} `json:"textDocument"`
		}
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return err
		}
		s.docs[p.TextDocument.URI] = p.TextDocument.Text
		return s.publish(p.TextDocument.URI)
	case "textDocument/didChange":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			ContentChanges []struct {
				Text  string `json:"text"`
				Range *struct {
					Start position `json:"start"`
					End   position `json:"end"`
				} `json:"range"`
			} `json:"contentChanges"`
		}
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return err
		}
		if len(p.ContentChanges) > 0 {
			text := s.docs[p.TextDocument.URI]
			for _, ch := range p.ContentChanges {
				if ch.Range == nil {
					text = ch.Text
				} else {
					text = applyChange(text, ch.Range.Start, ch.Range.End, ch.Text)
				}
			}
			s.docs[p.TextDocument.URI] = text
			return s.publish(p.TextDocument.URI)
		}
		return nil
	case "textDocument/didSave":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return err
		}
		return s.publish(p.TextDocument.URI)
	case "textDocument/didClose":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return err
		}
		delete(s.docs, p.TextDocument.URI)
		return s.notify("textDocument/publishDiagnostics", map[string]any{"uri": p.TextDocument.URI, "diagnostics": []diagnostic{}})
	case "textDocument/completion":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			Position position `json:"position"`
		}
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return err
		}
		items := completions(s.docs[p.TextDocument.URI], p.Position, uriPath(p.TextDocument.URI))
		return s.respond(msg.ID, items)
	case "textDocument/hover":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			Position position `json:"position"`
		}
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return err
		}
		return s.respond(msg.ID, hover(s.docs[p.TextDocument.URI], p.Position))
	case "textDocument/documentSymbol":
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		if err := json.Unmarshal(msg.Params, &p); err != nil {
			return err
		}
		return s.respond(msg.ID, symbols(s.docs[p.TextDocument.URI]))
	default:
		if msg.ID != nil {
			return s.send(rpcResponse{JSONRPC: "2.0", ID: msg.ID, Error: &rpcError{Code: -32601, Message: "method not found: " + msg.Method}})
		}
		return nil
	}
}

func (s *server) publish(uri string) error {
	path := uriPath(uri)
	diags := analyze(path, s.docs[uri])
	return s.notify("textDocument/publishDiagnostics", map[string]any{"uri": uri, "diagnostics": diags})
}

func uriPath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return uri
	}
	if u.Scheme == "file" {
		return filepath.FromSlash(u.Path)
	}
	return uri
}

func applyChange(text string, start, end position, replacement string) string {
	offset := func(p position) int {
		lineStart := 0
		line := 0
		for i := 0; i < len(text) && line < p.Line; i++ {
			if text[i] == '\n' {
				line++
				lineStart = i + 1
			}
		}
		o := lineStart + p.Character
		if o > len(text) {
			o = len(text)
		}
		return o
	}
	a, b := offset(start), offset(end)
	if a > b {
		a, b = b, a
	}
	return text[:a] + replacement + text[b:]
}

var (
	jsIdent   = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)
	eventName = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

var directiveNames = map[string]string{
	"bind:this":  "Expose a typed element to the component script: `bind:this=\"canvas\"` creates `refs.canvas`.",
	"bind:text":  "Bind an element's text content to a component script signal: `bind:text=\"count\"`.",
	"bind:value": "Bind a form control's value to a component script signal: `bind:value=\"name\"`.",
	"bind:show":  "Bind an element's visibility to a component script boolean signal: `bind:show=\"saved\"`.",
	"on:click":   "Bind a DOM click event to a component script handler: `on:click=\"increment\"`.",
	"on:input":   "Bind a DOM input event to a component script handler.",
	"on:change":  "Bind a DOM change event to a component script handler.",
	"on:submit":  "Bind a DOM submit event to a component script handler.",
	"on:keydown": "Bind a DOM keydown event to a component script handler.",
}

func hasSuffix(s, suffix string) bool { return strings.HasSuffix(s, suffix) }
func base(path string) string         { return filepath.Base(path) }

func analyze(path, text string) []diagnostic {
	out := []diagnostic{}
	rel := base(path)
	if !hasSuffix(rel, ".templ") && !hasSuffix(rel, ".templc") {
		return out
	}
	tf, err := templcsyntax.Parse(rel, []byte(text))
	if err != nil {
		line, col := 0, 0
		var pe ahparse.ParseError
		if errors.As(err, &pe) {
			line, col = pe.Pos.Line, pe.Pos.Col
			if line < 0 {
				line = 0
			}
			if col < 0 {
				col = 0
			}
		}
		msg := err.Error()
		out = append(out, diagnostic{
			Range:    lspRange{Start: position{Line: line, Character: col}, End: position{Line: line, Character: col + 1}},
			Severity: 1, Source: "templatic", Message: msg,
		})
		return out
	}
	templc := templcsyntax.IsTemplc(rel)
	var walk func([]parser.Node)
	walk = func(nodes []parser.Node) {
		for _, n := range nodes {
			el, ok := n.(*parser.Element)
			if !ok {
				if c, ok := n.(parser.CompositeNode); ok {
					walk(c.ChildNodes())
				}
				continue
			}
			for _, a := range el.Attributes {
				ca, ok := a.(*parser.ConstantAttribute)
				if !ok {
					continue
				}
				key := ca.Key.String()
				if !strings.HasPrefix(key, "bind:") && !strings.HasPrefix(key, "on:") {
					continue
				}
				line := int(ca.Range.From.Line)
				col := int(ca.Range.From.Col)
				if line > 0 {
					line--
				}
				pos := position{Line: line, Character: col}
				rng := lspRange{Start: pos, End: position{Line: pos.Line, Character: pos.Character + len(key)}}
				if !templc {
					out = append(out, diagnostic{Range: rng, Severity: 1, Source: "templatic", Message: fmt.Sprintf("templatic directive %q belongs in a .templc file", key)})
					continue
				}
				switch {
				case key == "bind:text", key == "bind:value", key == "bind:show", key == "bind:this":
					if !jsIdent.MatchString(ca.Value) {
						out = append(out, diagnostic{Range: rng, Severity: 1, Source: "templatic", Message: fmt.Sprintf("%s value %q must be a script identifier", key, ca.Value)})
					}
				case strings.HasPrefix(key, "bind:"):
					out = append(out, diagnostic{Range: rng, Severity: 1, Source: "templatic", Message: fmt.Sprintf("unknown binding directive %q (use bind:text, bind:value, bind:show or bind:this)", key)})
				default:
					ev := strings.TrimPrefix(key, "on:")
					if !eventName.MatchString(ev) || hasSuffix(ev, ".") {
						out = append(out, diagnostic{Range: rng, Severity: 1, Source: "templatic", Message: fmt.Sprintf("invalid event name %q", ev)})
					}
					if !jsIdent.MatchString(ca.Value) {
						out = append(out, diagnostic{Range: rng, Severity: 1, Source: "templatic", Message: fmt.Sprintf("%s value %q must be a script identifier", key, ca.Value)})
					}
				}
			}
			walk(el.Children)
		}
	}
	for _, n := range tf.Nodes {
		if comp, ok := n.(*parser.HTMLTemplate); ok {
			walk(comp.Children)
		}
	}
	return out
}

func scriptSymbols(text string) []string {
	set := map[string]bool{}
	scripts := regexp.MustCompile(`(?s)<script[^>]*>(.*?)</script>`).FindAllStringSubmatch(text, -1)
	decl := regexp.MustCompile(`(?m)^\s*(?:export\s+)?(?:async\s+)?(?:const|let|var)\s+([A-Za-z_$][A-Za-z0-9_$]*)|^\s*(?:export\s+)?(?:async\s+)?function\s+([A-Za-z_$][A-Za-z0-9_$]*)`)
	for _, sm := range scripts {
		for _, m := range decl.FindAllStringSubmatch(sm[1], -1) {
			for _, g := range m[1:] {
				if g != "" {
					set[g] = true
				}
			}
		}
	}
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func completions(text string, pos position, path string) []completionItem {
	lines := strings.Split(text, "\n")
	if pos.Line < 0 || pos.Line >= len(lines) {
		return nil
	}
	line := lines[pos.Line]
	if pos.Character > len(line) {
		pos.Character = len(line)
	}
	prefix := line[:pos.Character]
	var items []completionItem
	switch {
	case regexp.MustCompile(`bind:[A-Za-z]*$`).MatchString(prefix):
		for _, label := range []string{"bind:text", "bind:value", "bind:show", "bind:this"} {
			items = append(items, completionItem{Label: label, Kind: 14, InsertText: label, Detail: directiveNames[label]})
		}
	case regexp.MustCompile(`on:[A-Za-z.]*$`).MatchString(prefix):
		for _, label := range []string{"on:click", "on:input", "on:change", "on:submit", "on:keydown"} {
			items = append(items, completionItem{Label: label, Kind: 14, InsertText: label, Detail: directiveNames[label]})
		}
	case regexp.MustCompile(`(?:bind:text|bind:value|bind:show|on:[A-Za-z.-]+)\s*=\s*["'][A-Za-z0-9_$]*$`).MatchString(prefix):
		for _, name := range scriptSymbols(text) {
			items = append(items, completionItem{Label: name, Kind: 6, InsertText: name, Detail: "component script symbol"})
		}
	case regexp.MustCompile(`\btemplc?$`).MatchString(prefix) && hasSuffix(path, ".templc"):
		items = append(items, completionItem{Label: "templc", Kind: 14, InsertText: "templc", Detail: "templatic component declaration"})
	}
	return items
}

func hover(text string, pos position) any {
	lines := strings.Split(text, "\n")
	if pos.Line < 0 || pos.Line >= len(lines) {
		return nil
	}
	line := lines[pos.Line]
	word := regexp.MustCompile(`templc|(?:bind|on):[A-Za-z.-]+`).FindAllStringIndex(line, -1)
	for _, r := range word {
		if pos.Character >= r[0] && pos.Character <= r[1] {
			w := line[r[0]:r[1]]
			doc, ok := directiveNames[w]
			if !ok && w == "templc" {
				doc, ok = "templatic component declaration: uses templ's component model with templatic directives, scripts, styles and page generation.", true
			}
			if ok {
				return map[string]any{"contents": map[string]any{"kind": "markdown", "value": doc}}
			}
		}
	}
	return nil
}

func symbols(text string) []documentSymbol {
	var out []documentSymbol
	re := regexp.MustCompile(`(?m)^([ \t]*)(templc?)[ \t]+([A-Za-z_][A-Za-z0-9_]*)[ \t]*\(`)
	for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
		name := text[m[6]:m[7]]
		startLine := strings.Count(text[:m[0]], "\n")
		lineText := strings.Split(text[m[0]:], "\n")[0]
		selStart := strings.Index(lineText, name)
		out = append(out, documentSymbol{
			Name:           name,
			Kind:           12,
			Range:          lspRange{Start: position{Line: startLine, Character: 0}, End: position{Line: startLine, Character: len(lineText)}},
			SelectionRange: lspRange{Start: position{Line: startLine, Character: selStart}, End: position{Line: startLine, Character: selStart + len(name)}},
			Detail:         text[m[4]:m[5]],
		})
	}
	return out
}
