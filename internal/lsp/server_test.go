package lsp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestHoverOnHookDirective(t *testing.T) {
	const text = "<p hook:note-title={ label }>Note</p>"
	got := hover(text, position{Line: 0, Character: 14})
	if got == nil || !strings.Contains(fmt.Sprint(got), "templatic/hooks") {
		t.Fatalf("hook hover = %v", got)
	}
}

func frame(v any) string {
	b, _ := json.Marshal(v)
	return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(b), b)
}

func TestServerDiagnosticsCompletionsHoverSymbols(t *testing.T) {
	text := "package components\n\ntemplc Counter(props Props) {\n\t<div>\n\t\t<span bind:text=\"count\">0</span>\n\t\t<button on:click=\"increment\">+</button>\n\t\t<p bind:nope=\"x\">bad</p>\n\t</div>\n\t<script>\n\t\tconst count = state(0);\n\t\tconst increment = () => { count.value += 1; };\n\t</script>\n}\n"
	var in bytes.Buffer
	in.WriteString(frame(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{}}))
	in.WriteString(frame(map[string]any{"jsonrpc": "2.0", "method": "initialized", "params": map[string]any{}}))
	in.WriteString(frame(map[string]any{
		"jsonrpc": "2.0", "method": "textDocument/didOpen",
		"params": map[string]any{"textDocument": map[string]any{"uri": "file:///tmp/a.templc", "languageId": "templc", "version": 1, "text": text}},
	}))
	in.WriteString(frame(map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "textDocument/completion",
		"params": map[string]any{"textDocument": map[string]any{"uri": "file:///tmp/a.templc"}, "position": map[string]any{"line": 4, "character": 15}},
	}))
	in.WriteString(frame(map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "textDocument/hover",
		"params": map[string]any{"textDocument": map[string]any{"uri": "file:///tmp/a.templc"}, "position": map[string]any{"line": 4, "character": 9}},
	}))
	in.WriteString(frame(map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "textDocument/documentSymbol",
		"params": map[string]any{"textDocument": map[string]any{"uri": "file:///tmp/a.templc"}},
	}))
	in.WriteString(frame(map[string]any{"jsonrpc": "2.0", "id": 5, "method": "shutdown", "params": nil}))
	in.WriteString(frame(map[string]any{"jsonrpc": "2.0", "method": "exit", "params": nil}))
	var out bytes.Buffer
	if err := Run(&in, &out); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(bytes.NewReader(out.Bytes()))
	var msgs []rpcMessage
	for {
		m, err := readMessage(r)
		if err != nil {
			break
		}
		msgs = append(msgs, m)
	}
	var diags []diagnostic
	var completion string
	var hover string
	var symbols string
	for _, m := range msgs {
		raw, _ := json.Marshal(m)
		s := string(raw)
		if strings.Contains(s, "publishDiagnostics") {
			var p struct {
				Params struct {
					Diagnostics []diagnostic `json:"diagnostics"`
				} `json:"params"`
			}
			_ = json.Unmarshal(m.Params, &p.Params)
			diags = append(diags, p.Params.Diagnostics...)
		}
		if strings.Contains(s, `"id":2`) {
			completion = s
		}
		if strings.Contains(s, `"id":3`) {
			hover = s
		}
		if strings.Contains(s, `"id":4`) {
			symbols = s
		}
	}
	if len(diags) == 0 || !strings.Contains(diags[0].Message, "unknown binding directive") {
		t.Fatalf("diagnostics = %#v", diags)
	}
	if !strings.Contains(completion, "bind:text") {
		t.Fatalf("completion = %s", completion)
	}
	if !strings.Contains(hover, "Bind an element's text") {
		t.Fatalf("hover = %s", hover)
	}
	if !strings.Contains(symbols, `"Counter"`) {
		t.Fatalf("symbols = %s", symbols)
	}
}
