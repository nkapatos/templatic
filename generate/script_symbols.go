package generate

import (
	"fmt"
	"regexp"
	"strings"
)

// scriptSymbols are the top-level bindings a component script declares or imports.
type scriptSymbols struct {
	declared map[string]string // identifier -> "signal", "handler" or "value"
	imported map[string]bool
}

func (s scriptSymbols) isSignal(name string) bool {
	return s.declared[name] == "signal" || s.imported[name]
}

func (s scriptSymbols) isHandler(name string) bool {
	return s.declared[name] == "handler" || s.imported[name]
}

type scriptTok struct {
	val  string
	line int
}

var identPat = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)

func isIdent(s string) bool { return identPat.MatchString(s) }

func tokenizeScript(src string) []scriptTok {
	var out []scriptTok
	line := 1
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			i += 2
			for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
				if src[i] == '\n' {
					line++
				}
				i++
			}
			if i+1 < len(src) {
				i += 2
			}
		case c == '"' || c == '\'' || c == '`':
			q := c
			i++
			for i < len(src) {
				if src[i] == '\\' {
					i += 2
					continue
				}
				if src[i] == q {
					i++
					break
				}
				if src[i] == '\n' {
					line++
				}
				i++
			}
			out = append(out, scriptTok{val: "\"\"", line: line})
		case isIdentByte(c):
			j := i + 1
			for j < len(src) && isIdentByte(src[j]) {
				j++
			}
			out = append(out, scriptTok{val: src[i:j], line: line})
			i = j
		default:
			if c == '=' && i+1 < len(src) && src[i+1] == '>' {
				out = append(out, scriptTok{val: "=>", line: line})
				i += 2
				continue
			}
			out = append(out, scriptTok{val: string(c), line: line})
			i++
		}
	}
	return out
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func analyzeScript(script string) scriptSymbols {
	s := scriptSymbols{declared: map[string]string{}, imported: map[string]bool{}}
	imports, body := splitScriptImports(script)
	for _, imp := range imports {
		addImportSymbols(&s, imp)
	}
	toks := tokenizeScript(body)
	depthB, depthP, depthS := 0, 0, 0
	for i := 0; i < len(toks); i++ {
		t := toks[i].val
		switch t {
		case "{":
			depthB++
			continue
		case "}":
			if depthB > 0 {
				depthB--
			}
			continue
		case "(":
			depthP++
			continue
		case ")":
			if depthP > 0 {
				depthP--
			}
			continue
		case "[":
			depthS++
			continue
		case "]":
			if depthS > 0 {
				depthS--
			}
			continue
		}
		if depthB != 0 || depthP != 0 || depthS != 0 {
			continue
		}
		switch t {
		case "export", "default", "declare":
			continue
		case "async":
			if i+1 < len(toks) && toks[i+1].val == "function" {
				i++
				t = "function"
			} else {
				continue
			}
			fallthrough
		case "function":
			if i+1 < len(toks) && isIdent(toks[i+1].val) {
				s.declared[toks[i+1].val] = "handler"
				i++
			}
		case "class":
			if i+1 < len(toks) && isIdent(toks[i+1].val) {
				s.declared[toks[i+1].val] = "handler"
				i++
			}
		case "const", "let", "var":
			i = parseVarDecl(toks, i+1, &s)
		}
	}
	return s
}

// parseVarDecl reads top-level declarators after const/let/var and returns the
// index of the last token consumed.
func parseVarDecl(toks []scriptTok, i int, s *scriptSymbols) int {
	depthB, depthP, depthS := 0, 0, 0
	start := i
	end := i
	for j := i; j < len(toks); j++ {
		t := toks[j]
		switch t.val {
		case "{", "(", "[":
			if t.val == "{" {
				depthB++
			} else if t.val == "(" {
				depthP++
			} else {
				depthS++
			}
		case "}", ")", "]":
			if t.val == "}" {
				depthB--
			} else if t.val == ")" {
				depthP--
			} else {
				depthS--
			}
		}
		if depthB == 0 && depthP == 0 && depthS == 0 {
			if t.val == ";" {
				end = j
				break
			}
			if j > start {
				prev := toks[j-1]
				if t.line > prev.line && t.val != "," && prev.val != "," && prev.val != "=" && prev.val != "=>" && prev.val != "." && prev.val != "+" && prev.val != "-" && prev.val != "&&" && prev.val != "||" && prev.val != "?" && prev.val != ":" {
					end = j - 1
					break
				}
			}
		}
		if j+1 < len(toks) && t.line < toks[j+1].line && depthB == 0 && depthP == 0 && depthS == 0 && toks[j+1].val != "." && toks[j+1].val != "(" && toks[j+1].val != "[" && toks[j+1].val != "=>" && t.val != "," && t.val != "=" && t.val != "=>" && t.val != "&&" && t.val != "||" && t.val != "?" && t.val != ":" {
			end = j
			break
		}
		end = j
	}
	checkDeclarator := func(from, to int) {
		if from > to || from >= len(toks) || !isIdent(toks[from].val) {
			return
		}
		name := toks[from].val
		kind := "value"
		k := from + 1
		for k <= to && toks[k].val != "=" && toks[k].val != "," && toks[k].val != ";" {
			k++
		}
		if k <= to && toks[k].val == "=" {
			var init []string
			dB, dP, dS := 0, 0, 0
			for m := k + 1; m <= to; m++ {
				switch toks[m].val {
				case "{", "(", "[":
					if toks[m].val == "{" {
						dB++
					} else if toks[m].val == "(" {
						dP++
					} else {
						dS++
					}
				case "}", ")", "]":
					if toks[m].val == "}" {
						dB--
					} else if toks[m].val == ")" {
						dP--
					} else {
						dS--
					}
				}
				if dB == 0 && dP == 0 && dS == 0 && toks[m].val == "," {
					break
				}
				init = append(init, toks[m].val)
			}
			if len(init) >= 2 && init[0] == "state" && init[1] == "(" {
				kind = "signal"
			} else if len(init) > 0 && (init[0] == "function" || hasArrow(init)) {
				kind = "handler"
			}
		}
		s.declared[name] = kind
	}
	from := start
	dB, dP, dS := 0, 0, 0
	for j := start; j <= end && j < len(toks); j++ {
		switch toks[j].val {
		case "{", "(", "[":
			if toks[j].val == "{" {
				dB++
			} else if toks[j].val == "(" {
				dP++
			} else {
				dS++
			}
		case "}", ")", "]":
			if toks[j].val == "}" {
				dB--
			} else if toks[j].val == ")" {
				dP--
			} else {
				dS--
			}
		}
		if dB == 0 && dP == 0 && dS == 0 && toks[j].val == "," {
			checkDeclarator(from, j-1)
			from = j + 1
		}
	}
	checkDeclarator(from, end)
	return end
}

func hasArrow(toks []string) bool {
	for _, t := range toks {
		if t == "=>" {
			return true
		}
	}
	return false
}

func addImportSymbols(s *scriptSymbols, decl string) {
	decl = strings.TrimSpace(decl)
	decl = strings.TrimPrefix(decl, "import ")
	decl = strings.TrimPrefix(decl, "type ")
	if i := strings.Index(decl, " from "); i >= 0 {
		decl = strings.TrimSpace(decl[:i])
	}
	if decl == "" || strings.HasPrefix(decl, "\"") || strings.HasPrefix(decl, "'") {
		return
	}
	if l := strings.Index(decl, "{"); l >= 0 {
		// default import before the brace
		pre := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(decl[:l]), ","))
		if isIdent(pre) {
			s.imported[pre] = true
		}
		r := strings.Index(decl[l:], "}")
		if r >= 0 {
			inside := decl[l+1 : l+r]
			for _, part := range strings.Split(inside, ",") {
				part = strings.TrimSpace(part)
				if part == "" {
					continue
				}
				if k := strings.Index(part, " as "); k >= 0 {
					part = strings.TrimSpace(part[k+4:])
				}
				if isIdent(part) {
					s.imported[part] = true
				}
			}
		}
		return
	}
	if k := strings.Index(decl, " as "); k >= 0 {
		name := strings.TrimSpace(decl[k+4:])
		if isIdent(name) {
			s.imported[name] = true
		}
		return
	}
	name := strings.TrimSpace(strings.TrimSuffix(decl, ","))
	if isIdent(name) {
		s.imported[name] = true
	}
}

func directiveLabel(kind, event string) string {
	if kind == "on" {
		return "on:" + event
	}
	return "bind:" + kind
}

func validateDirectives(cc *clientComponent) error {
	if len(cc.Bindings) == 0 {
		return nil
	}
	if !cc.HasScript {
		return fmt.Errorf("uses %s but has no <script> block", directiveLabel(cc.Bindings[0].Kind, cc.Bindings[0].Event))
	}
	syms := analyzeScript(cc.Script)
	for _, b := range cc.Bindings {
		switch b.Kind {
		case "on":
			if !syms.isHandler(b.Name) {
				if kind, ok := syms.declared[b.Name]; ok {
					return fmt.Errorf("%s=%q must name a function in the component script, got %s", directiveLabel(b.Kind, b.Event), b.Name, kind)
				}
				return fmt.Errorf("%s=%q is not declared in the component script", directiveLabel(b.Kind, b.Event), b.Name)
			}
		default:
			if !syms.isSignal(b.Name) {
				if kind, ok := syms.declared[b.Name]; ok {
					return fmt.Errorf("%s=%q must name a signal created with state(...), got %s", directiveLabel(b.Kind, b.Event), b.Name, kind)
				}
				return fmt.Errorf("%s=%q is not declared in the component script", directiveLabel(b.Kind, b.Event), b.Name)
			}
		}
	}
	return nil
}
