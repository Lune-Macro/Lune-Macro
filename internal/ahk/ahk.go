// Package ahk runs the small subset of AutoHotkey v2 that Natro Macro's field paths
// and gather patterns are written in, so those files can be used as they are.
//
// Supported: variables (case-insensitive), := assignments, numbers, strings with
// implicit concatenation, + - * / // arithmetic, comparisons, && || ! and/or/not,
// if / else if / else, loop N, switch/case/default, comma-separated statements,
// command-style calls (Sleep 500, send "...") and the functions listed in call().
// Anything else is a parse or run error, never silently skipped.
package ahk

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Host performs the actions a script asks for. Durations are milliseconds.
type Host interface {
	Send(keys string) error   // AHK Send syntax: {key down}, {key up}, {key N}, {key}, literal keys
	Walk(tiles float64) error // move for this many tiles (keys must already be held)
	Sleep(ms float64) error
	SetKeyDelay(ms float64)
	Call(name string, args []Value) (Value, bool, error) // extra functions (nm_gotoramp...); ok=false if unknown
}

// Value is a float64 or a string.
type Value any

// ---------- lexer ----------

type tkind int

const (
	tEOF tkind = iota
	tNL
	tNum
	tStr
	tIdent
	tOp
)

type token struct {
	k     tkind
	s     string
	n     float64
	line  int
	space bool // whitespace before this token
}

func lex(src string) ([]token, error) {
	src = strings.TrimPrefix(src, "\ufeff")
	var out []token
	line, i := 1, 0
	space := true
	for i < len(src) {
		c := src[i]
		switch {
		case c == '\n':
			out = append(out, token{k: tNL, line: line})
			line++
			i++
			space = true
			continue
		case c == ' ' || c == '\t' || c == '\r':
			i++
			space = true
			continue
		case c == ';' && space: // comment to end of line
			for i < len(src) && src[i] != '\n' {
				i++
			}
			continue
		case c == '/' && i+1 < len(src) && src[i+1] == '*' && space:
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return nil, fmt.Errorf("line %d: unclosed comment", line)
			}
			line += strings.Count(src[i:i+2+end], "\n")
			i += end + 4
			continue
		case c == '"' || c == '\'':
			j := i + 1
			var b strings.Builder
			for j < len(src) && src[j] != c {
				if src[j] == '`' && j+1 < len(src) { // AHK escape
					j++
					switch src[j] {
					case 'n':
						b.WriteByte('\n')
					case 't':
						b.WriteByte('\t')
					default:
						b.WriteByte(src[j])
					}
				} else {
					if src[j] == '\n' {
						return nil, fmt.Errorf("line %d: unclosed string", line)
					}
					b.WriteByte(src[j])
				}
				j++
			}
			if j >= len(src) {
				return nil, fmt.Errorf("line %d: unclosed string", line)
			}
			out = append(out, token{k: tStr, s: b.String(), line: line, space: space})
			i = j + 1
		case c >= '0' && c <= '9' || (c == '.' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9'):
			j := i
			if strings.HasPrefix(src[i:], "0x") || strings.HasPrefix(src[i:], "0X") {
				j += 2
				for j < len(src) && strings.ContainsRune("0123456789abcdefABCDEF", rune(src[j])) {
					j++
				}
				v, err := strconv.ParseInt(src[i+2:j], 16, 64)
				if err != nil {
					return nil, fmt.Errorf("line %d: bad number %q", line, src[i:j])
				}
				out = append(out, token{k: tNum, n: float64(v), line: line, space: space})
			} else {
				for j < len(src) && (src[j] >= '0' && src[j] <= '9' || src[j] == '.') {
					j++
				}
				v, err := strconv.ParseFloat(src[i:j], 64)
				if err != nil {
					return nil, fmt.Errorf("line %d: bad number %q", line, src[i:j])
				}
				out = append(out, token{k: tNum, n: v, line: line, space: space})
			}
			i = j
		case c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			j := i
			for j < len(src) && (src[j] == '_' || src[j] >= 'a' && src[j] <= 'z' || src[j] >= 'A' && src[j] <= 'Z' || src[j] >= '0' && src[j] <= '9') {
				j++
			}
			out = append(out, token{k: tIdent, s: src[i:j], line: line, space: space})
			i = j
		default:
			ops := []string{"**", ":=", "==", "!=", "<>", "<=", ">=", "&&", "||", "//", "+=", "-=", "*=", "/=", "~=",
				"+", "-", "*", "/", "(", ")", "{", "}", ",", "<", ">", "=", "!", ":", ".", "?"}
			found := ""
			for _, op := range ops {
				if strings.HasPrefix(src[i:], op) {
					found = op
					break
				}
			}
			if found == "" {
				return nil, fmt.Errorf("line %d: unexpected %q", line, string(c))
			}
			out = append(out, token{k: tOp, s: found, line: line, space: space})
			i += len(found)
		}
		space = false
	}
	out = append(out, token{k: tNL, line: line}, token{k: tEOF, line: line})
	return out, nil
}

// ---------- AST ----------

type node interface{}

type (
	numLit struct{ v float64 }
	strLit struct{ v string }
	varRef struct{ name string }
	unary  struct {
		op string
		x  node
	}
	binary struct {
		op   string
		a, b node
	}
	concat  struct{ parts []node }
	callExp struct {
		name string
		args []node
		line int
	}
	assign struct {
		name, op string
		x        node
	}
	exprList struct{ xs []node }
	ifStmt   struct {
		cond      node
		then, els []node
	}
	loopStmt struct {
		count node
		body  []node
	}
	caseClause struct {
		vals []node // nil = default
		body []node
	}
	switchStmt struct {
		x     node
		cases []caseClause
	}
)

// Script is a parsed path or pattern.
type Script struct{ body []node }

// ---------- parser ----------

type parser struct {
	t []token
	p int
}

func (ps *parser) peek() token { return ps.t[ps.p] }
func (ps *parser) next() token { t := ps.t[ps.p]; ps.p++; return t }
func (ps *parser) isOp(s string) bool {
	t := ps.peek()
	return t.k == tOp && t.s == s
}
func (ps *parser) isWord(s string) bool {
	t := ps.peek()
	return t.k == tIdent && strings.EqualFold(t.s, s)
}
func (ps *parser) skipNL() {
	for ps.peek().k == tNL {
		ps.p++
	}
}
func (ps *parser) errf(format string, a ...any) error {
	return fmt.Errorf("line %d: %s", ps.peek().line, fmt.Sprintf(format, a...))
}

// Parse turns source into a Script. Errors name the line.
func Parse(src string) (*Script, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	ps := &parser{t: toks}
	body, err := ps.block(true)
	if err != nil {
		return nil, err
	}
	return &Script{body: body}, nil
}

// block parses statements until '}' (or EOF at top level).
func (ps *parser) block(top bool) ([]node, error) {
	var out []node
	for {
		ps.skipNL()
		t := ps.peek()
		if t.k == tEOF {
			if top {
				return out, nil
			}
			return nil, ps.errf("missing }")
		}
		if t.k == tOp && t.s == "}" {
			if top {
				return nil, ps.errf("unexpected }")
			}
			return out, nil
		}
		st, err := ps.statement()
		if err != nil {
			return nil, err
		}
		out = append(out, st...)
	}
}

// body parses `{ ... }` or a single statement (for if/else/loop).
func (ps *parser) body() ([]node, error) {
	ps.skipNL()
	if ps.isOp("{") {
		ps.next()
		b, err := ps.block(false)
		if err != nil {
			return nil, err
		}
		ps.next() // }
		return b, nil
	}
	return ps.statement()
}

func (ps *parser) endStmt() error {
	t := ps.peek()
	if t.k == tNL || t.k == tEOF || (t.k == tOp && t.s == "}") {
		return nil
	}
	return ps.errf("unexpected %q", t.s)
}

func (ps *parser) statement() ([]node, error) {
	t := ps.peek()
	if t.k == tIdent {
		switch strings.ToLower(t.s) {
		case "if":
			return ps.ifStatement()
		case "loop":
			ps.next()
			cnt, err := ps.expr()
			if err != nil {
				return nil, err
			}
			b, err := ps.body()
			if err != nil {
				return nil, err
			}
			return []node{loopStmt{cnt, b}}, nil
		case "switch":
			return ps.switchStatement()
		case "global", "local", "static":
			return nil, ps.errf("%s isn't supported in paths", t.s)
		}
		// command style: Name args   (no "(" right after the name, or a space before "(")
		nt := ps.t[ps.p+1]
		isAssign := nt.k == tOp && (nt.s == ":=" || nt.s == "+=" || nt.s == "-=" || nt.s == "*=" || nt.s == "/=")
		callParen := nt.k == tOp && nt.s == "(" && !nt.space
		if !isAssign && !callParen && nt.k != tOp {
			ps.next()
			var args []node
			if ps.peek().k != tNL && ps.peek().k != tEOF && !ps.isOp("}") {
				for {
					a, err := ps.expr()
					if err != nil {
						return nil, err
					}
					args = append(args, a)
					if !ps.isOp(",") {
						break
					}
					ps.next()
				}
			}
			if err := ps.endStmt(); err != nil {
				return nil, err
			}
			return []node{callExp{name: t.s, args: args, line: t.line}}, nil
		}
		if nt.k == tNL || nt.k == tEOF {
			ps.next()
			return []node{callExp{name: t.s, line: t.line}}, nil
		}
	}
	// expression statement(s), comma separated
	var xs []node
	for {
		x, err := ps.stmtExpr()
		if err != nil {
			return nil, err
		}
		xs = append(xs, x)
		if !ps.isOp(",") {
			break
		}
		ps.next()
	}
	if err := ps.endStmt(); err != nil {
		return nil, err
	}
	return xs, nil
}

func (ps *parser) stmtExpr() (node, error) {
	t := ps.peek()
	if t.k == tIdent {
		nt := ps.t[ps.p+1]
		if nt.k == tOp && (nt.s == ":=" || nt.s == "+=" || nt.s == "-=" || nt.s == "*=" || nt.s == "/=") {
			ps.p += 2
			x, err := ps.expr()
			if err != nil {
				return nil, err
			}
			return assign{name: strings.ToLower(t.s), op: nt.s, x: x}, nil
		}
	}
	return ps.expr()
}

func (ps *parser) ifStatement() ([]node, error) {
	ps.next() // if
	cond, err := ps.expr()
	if err != nil {
		return nil, err
	}
	then, err := ps.body()
	if err != nil {
		return nil, err
	}
	st := ifStmt{cond: cond, then: then}
	save := ps.p
	ps.skipNL()
	if ps.isWord("else") {
		ps.next()
		if ps.isWord("if") {
			els, err := ps.ifStatement()
			if err != nil {
				return nil, err
			}
			st.els = els
		} else {
			els, err := ps.body()
			if err != nil {
				return nil, err
			}
			st.els = els
		}
	} else {
		ps.p = save
	}
	return []node{st}, nil
}

func (ps *parser) switchStatement() ([]node, error) {
	ps.next() // switch
	x, err := ps.expr()
	if err != nil {
		return nil, err
	}
	ps.skipNL()
	if !ps.isOp("{") {
		return nil, ps.errf("switch needs {")
	}
	ps.next()
	st := switchStmt{x: x}
	for {
		ps.skipNL()
		if ps.isOp("}") {
			ps.next()
			return []node{st}, nil
		}
		var cl caseClause
		switch {
		case ps.isWord("case"):
			ps.next()
			for {
				v, err := ps.expr()
				if err != nil {
					return nil, err
				}
				cl.vals = append(cl.vals, v)
				if !ps.isOp(",") {
					break
				}
				ps.next()
			}
		case ps.isWord("default"):
			ps.next()
		default:
			return nil, ps.errf("expected case or default")
		}
		if !ps.isOp(":") {
			return nil, ps.errf("expected :")
		}
		ps.next()
		for {
			ps.skipNL()
			if ps.isWord("case") || ps.isWord("default") || ps.isOp("}") {
				break
			}
			s, err := ps.statement()
			if err != nil {
				return nil, err
			}
			cl.body = append(cl.body, s...)
		}
		st.cases = append(st.cases, cl)
	}
}

// expression precedence (low → high): || , && , ! , comparison , concat , + - , * / // , unary , primary
func (ps *parser) expr() (node, error) { return ps.or() }

func (ps *parser) or() (node, error) {
	a, err := ps.and()
	if err != nil {
		return nil, err
	}
	for ps.isOp("||") || ps.isWord("or") {
		ps.next()
		b, err := ps.and()
		if err != nil {
			return nil, err
		}
		a = binary{"||", a, b}
	}
	return a, nil
}

func (ps *parser) and() (node, error) {
	a, err := ps.not()
	if err != nil {
		return nil, err
	}
	for ps.isOp("&&") || ps.isWord("and") {
		ps.next()
		b, err := ps.not()
		if err != nil {
			return nil, err
		}
		a = binary{"&&", a, b}
	}
	return a, nil
}

func (ps *parser) not() (node, error) {
	if ps.isWord("not") {
		ps.next()
		x, err := ps.not()
		return unary{"!", x}, err
	}
	return ps.compare()
}

func (ps *parser) compare() (node, error) {
	a, err := ps.concat()
	if err != nil {
		return nil, err
	}
	for {
		t := ps.peek()
		if t.k == tOp && (t.s == "=" || t.s == "==" || t.s == "!=" || t.s == "<>" || t.s == "<" || t.s == ">" || t.s == "<=" || t.s == ">=") {
			ps.next()
			b, err := ps.concat()
			if err != nil {
				return nil, err
			}
			a = binary{t.s, a, b}
			continue
		}
		return a, nil
	}
}

// startsOperand: can this token begin an operand of an implicit concatenation?
func (ps *parser) startsOperand() bool {
	t := ps.peek()
	if !t.space {
		return false
	}
	switch t.k {
	case tStr, tNum:
		return true
	case tIdent:
		l := strings.ToLower(t.s)
		return l != "and" && l != "or" && l != "not"
	case tOp:
		return t.s == "(" || t.s == "!"
	}
	return false
}

func (ps *parser) concat() (node, error) {
	a, err := ps.additive()
	if err != nil {
		return nil, err
	}
	parts := []node{a}
	for {
		if ps.isOp(".") { // explicit concat
			ps.next()
		} else if !ps.startsOperand() {
			break
		}
		b, err := ps.additive()
		if err != nil {
			return nil, err
		}
		parts = append(parts, b)
	}
	if len(parts) == 1 {
		return a, nil
	}
	return concat{parts}, nil
}

func (ps *parser) additive() (node, error) {
	a, err := ps.term()
	if err != nil {
		return nil, err
	}
	for ps.isOp("+") || ps.isOp("-") {
		// "a -b" with a space before and none after is still subtraction in AHK v2 expressions here
		op := ps.next().s
		b, err := ps.term()
		if err != nil {
			return nil, err
		}
		a = binary{op, a, b}
	}
	return a, nil
}

func (ps *parser) term() (node, error) {
	a, err := ps.power()
	if err != nil {
		return nil, err
	}
	for ps.isOp("*") || ps.isOp("/") || ps.isOp("//") {
		op := ps.next().s
		b, err := ps.power()
		if err != nil {
			return nil, err
		}
		a = binary{op, a, b}
	}
	return a, nil
}

func (ps *parser) power() (node, error) {
	a, err := ps.unaryExp()
	if err != nil {
		return nil, err
	}
	if ps.isOp("**") {
		ps.next()
		b, err := ps.power() // right-associative
		if err != nil {
			return nil, err
		}
		return binary{"**", a, b}, nil
	}
	return a, nil
}

func (ps *parser) unaryExp() (node, error) {
	if ps.isOp("-") || ps.isOp("!") || ps.isOp("+") {
		op := ps.next().s
		x, err := ps.unaryExp()
		if err != nil {
			return nil, err
		}
		if op == "+" {
			return x, nil
		}
		return unary{op, x}, nil
	}
	return ps.primary()
}

func (ps *parser) primary() (node, error) {
	t := ps.next()
	switch t.k {
	case tNum:
		return numLit{t.n}, nil
	case tStr:
		return strLit{t.s}, nil
	case tIdent:
		if ps.isOp("(") && !ps.peek().space {
			ps.next()
			var args []node
			ps.skipNL()
			if !ps.isOp(")") {
				for {
					ps.skipNL()
					a, err := ps.expr()
					if err != nil {
						return nil, err
					}
					args = append(args, a)
					ps.skipNL()
					if !ps.isOp(",") {
						break
					}
					ps.next()
				}
			}
			if !ps.isOp(")") {
				return nil, ps.errf("expected )")
			}
			ps.next()
			return callExp{name: t.s, args: args, line: t.line}, nil
		}
		return varRef{strings.ToLower(t.s)}, nil
	case tOp:
		if t.s == "(" {
			x, err := ps.expr()
			if err != nil {
				return nil, err
			}
			if !ps.isOp(")") {
				return nil, ps.errf("expected )")
			}
			ps.next()
			return x, nil
		}
	}
	return nil, fmt.Errorf("line %d: unexpected %q", t.line, t.s)
}

// ---------- evaluator ----------

// Runner executes a script with a set of variables.
type Runner struct {
	Host     Host
	Vars     map[string]Value // lower-case names
	idx      []float64        // A_Index stack
	keyDelay float64
	steps    int
	MaxSteps int // safety stop for runaway scripts (0 = 1,000,000)
}

// NewRunner makes a runner; vars are copied with lower-case names.
func NewRunner(h Host, vars map[string]Value) *Runner {
	r := &Runner{Host: h, Vars: map[string]Value{}}
	for k, v := range vars {
		r.Vars[strings.ToLower(k)] = v
	}
	return r
}

type stopErr struct{ err error }

// Run executes the script.
func (r *Runner) Run(s *Script) error { return r.exec(s.body) }

func (r *Runner) exec(body []node) error {
	for _, n := range body {
		if err := r.stmt(n); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) stmt(n node) error {
	r.steps++
	max := r.MaxSteps
	if max == 0 {
		max = 1_000_000
	}
	if r.steps > max {
		return fmt.Errorf("script ran too long")
	}
	switch s := n.(type) {
	case ifStmt:
		c, err := r.eval(s.cond)
		if err != nil {
			return err
		}
		if truthy(c) {
			return r.exec(s.then)
		}
		return r.exec(s.els)
	case loopStmt:
		c, err := r.eval(s.count)
		if err != nil {
			return err
		}
		cnt := int(num(c))
		if cnt > 100000 {
			return fmt.Errorf("loop count %d is too big", cnt)
		}
		r.idx = append(r.idx, 0)
		defer func() { r.idx = r.idx[:len(r.idx)-1] }()
		for i := 1; i <= cnt; i++ {
			r.idx[len(r.idx)-1] = float64(i)
			if err := r.exec(s.body); err != nil {
				return err
			}
		}
		return nil
	case switchStmt:
		x, err := r.eval(s.x)
		if err != nil {
			return err
		}
		var def *caseClause
		for i := range s.cases {
			cl := &s.cases[i]
			if cl.vals == nil {
				def = cl
				continue
			}
			for _, v := range cl.vals {
				cv, err := r.eval(v)
				if err != nil {
					return err
				}
				if equal(x, cv) {
					return r.exec(cl.body)
				}
			}
		}
		if def != nil {
			return r.exec(def.body)
		}
		return nil
	default:
		_, err := r.eval(n)
		return err
	}
}

func (r *Runner) eval(n node) (Value, error) {
	switch x := n.(type) {
	case numLit:
		return x.v, nil
	case strLit:
		return x.v, nil
	case varRef:
		switch x.name {
		case "a_index":
			if len(r.idx) == 0 {
				return 0.0, nil
			}
			return r.idx[len(r.idx)-1], nil
		case "a_keydelay":
			return r.keyDelay, nil
		case "true":
			return 1.0, nil
		case "false":
			return 0.0, nil
		}
		v, ok := r.Vars[x.name]
		if !ok {
			return nil, fmt.Errorf("unknown variable %q", x.name)
		}
		return v, nil
	case assign:
		v, err := r.eval(x.x)
		if err != nil {
			return nil, err
		}
		if x.op != ":=" {
			old, ok := r.Vars[x.name]
			if !ok {
				return nil, fmt.Errorf("unknown variable %q", x.name)
			}
			v = arith(x.op[:1], old, v)
		}
		r.Vars[x.name] = v
		return v, nil
	case unary:
		v, err := r.eval(x.x)
		if err != nil {
			return nil, err
		}
		if x.op == "-" {
			return -num(v), nil
		}
		return b2f(!truthy(v)), nil
	case binary:
		a, err := r.eval(x.a)
		if err != nil {
			return nil, err
		}
		if x.op == "&&" {
			if !truthy(a) {
				return 0.0, nil
			}
			b, err := r.eval(x.b)
			return b2f(truthy(b)), err
		}
		if x.op == "||" {
			if truthy(a) {
				return 1.0, nil
			}
			b, err := r.eval(x.b)
			return b2f(truthy(b)), err
		}
		b, err := r.eval(x.b)
		if err != nil {
			return nil, err
		}
		switch x.op {
		case "=", "==":
			return b2f(equal(a, b)), nil
		case "!=", "<>":
			return b2f(!equal(a, b)), nil
		case "<", ">", "<=", ">=":
			c := compareVals(a, b)
			return b2f(map[string]bool{"<": c < 0, ">": c > 0, "<=": c <= 0, ">=": c >= 0}[x.op]), nil
		}
		return arith(x.op, a, b), nil
	case concat:
		var sb strings.Builder
		for _, p := range x.parts {
			v, err := r.eval(p)
			if err != nil {
				return nil, err
			}
			sb.WriteString(str(v))
		}
		return sb.String(), nil
	case callExp:
		return r.call(x)
	}
	return nil, fmt.Errorf("can't run %T", n)
}

func (r *Runner) call(c callExp) (Value, error) {
	args := make([]Value, len(c.args))
	for i, a := range c.args {
		v, err := r.eval(a)
		if err != nil {
			return nil, err
		}
		args[i] = v
	}
	need := func(n int) error {
		if len(args) < n {
			return fmt.Errorf("line %d: %s needs %d argument(s)", c.line, c.name, n)
		}
		return nil
	}
	switch strings.ToLower(c.name) {
	case "send", "sendinput", "sendevent", "sendplay":
		if err := need(1); err != nil {
			return nil, err
		}
		return "", r.Host.Send(str(args[0]))
	case "sleep", "hypersleep":
		if err := need(1); err != nil {
			return nil, err
		}
		return "", r.Host.Sleep(num(args[0]))
	case "walk":
		if err := need(1); err != nil {
			return nil, err
		}
		return "", r.Host.Walk(num(args[0]))
	case "nm_walk":
		if err := need(2); err != nil {
			return nil, err
		}
		down, up := "{"+str(args[1])+" down}", "{"+str(args[1])+" up}"
		if len(args) > 2 && str(args[2]) != "" && str(args[2]) != "0" {
			down += "{" + str(args[2]) + " down}"
			up += "{" + str(args[2]) + " up}"
		}
		if err := r.Host.Send(down); err != nil {
			return nil, err
		}
		werr := r.Host.Walk(num(args[0]))
		if err := r.Host.Send(up); err != nil {
			return nil, err
		}
		return "", werr
	case "setkeydelay":
		if len(args) > 0 {
			r.keyDelay = num(args[0])
			r.Host.SetKeyDelay(r.keyDelay)
		}
		return "", nil
	case "sqrt":
		return math.Sqrt(num(arg(args, 0))), nil
	case "abs":
		return math.Abs(num(arg(args, 0))), nil
	case "round":
		p := math.Pow(10, num(arg(args, 1)))
		return math.Round(num(arg(args, 0))*p) / p, nil
	case "floor":
		return math.Floor(num(arg(args, 0))), nil
	case "ceil":
		return math.Ceil(num(arg(args, 0))), nil
	case "mod":
		return math.Mod(num(arg(args, 0)), num(arg(args, 1))), nil
	case "min", "max":
		if err := need(1); err != nil {
			return nil, err
		}
		m := num(args[0])
		for _, a := range args[1:] {
			if strings.EqualFold(c.name, "min") {
				m = math.Min(m, num(a))
			} else {
				m = math.Max(m, num(a))
			}
		}
		return m, nil
	}
	v, ok, err := r.Host.Call(strings.ToLower(c.name), args)
	if !ok {
		return nil, fmt.Errorf("line %d: unknown function %s()", c.line, c.name)
	}
	return v, err
}

func arg(a []Value, i int) Value {
	if i < len(a) {
		return a[i]
	}
	return 0.0
}

// ---------- values ----------

func num(v Value) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil {
			return 0
		}
		return f
	}
	return 0
}

func isNum(v Value) bool {
	switch x := v.(type) {
	case float64:
		return true
	case string:
		_, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return err == nil && strings.TrimSpace(x) != ""
	}
	return false
}

func str(v Value) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e15 {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return ""
}

func truthy(v Value) bool {
	switch x := v.(type) {
	case float64:
		return x != 0
	case string:
		return x != "" && x != "0"
	}
	return false
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func equal(a, b Value) bool {
	if isNum(a) && isNum(b) {
		return num(a) == num(b)
	}
	return strings.EqualFold(str(a), str(b))
}

func compareVals(a, b Value) int {
	if isNum(a) && isNum(b) {
		x, y := num(a), num(b)
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
		return 0
	}
	return strings.Compare(strings.ToLower(str(a)), strings.ToLower(str(b)))
}

func arith(op string, a, b Value) Value {
	x, y := num(a), num(b)
	switch op {
	case "+":
		return x + y
	case "-":
		return x - y
	case "*":
		return x * y
	case "/":
		if y == 0 {
			return 0.0
		}
		return x / y
	case "**":
		return math.Pow(x, y)
	case "//":
		if y == 0 {
			return 0.0
		}
		return math.Trunc(x / y)
	}
	return 0.0
}

// ---------- Send syntax ----------

// KeyEvent is one step of a Send string.
type KeyEvent struct {
	Key    string // as written: "sc011", "e", "space"
	Action string // "down", "up" or "tap"
	Count  int    // for taps
}

// ParseSend splits AHK Send text into key events. Stray "}" characters are ignored.
func ParseSend(s string) ([]KeyEvent, error) {
	var out []KeyEvent
	for i := 0; i < len(s); {
		c := s[i]
		if c == '{' {
			end := strings.IndexByte(s[i+1:], '}')
			if end == 0 && i+2 < len(s) && s[i+2] == '}' { // "{}}" means the } key
				out = append(out, KeyEvent{Key: "}", Action: "tap", Count: 1})
				i += 3
				continue
			}
			if end < 0 {
				return nil, fmt.Errorf("unclosed { in %q", s)
			}
			inner := strings.Fields(s[i+1 : i+1+end])
			i += end + 2
			if len(inner) == 0 {
				continue
			}
			ev := KeyEvent{Key: strings.ToLower(inner[0]), Action: "tap", Count: 1}
			if len(inner) > 1 {
				switch strings.ToLower(inner[1]) {
				case "down":
					ev.Action = "down"
				case "up":
					ev.Action = "up"
				default:
					n, err := strconv.Atoi(inner[1])
					if err != nil || n < 0 || n > 200 {
						return nil, fmt.Errorf("bad key count in %q", s)
					}
					ev.Count = n
				}
			}
			out = append(out, ev)
			continue
		}
		if c == '}' { // stray brace (a typo in one Natro pattern): ignore it
			i++
			continue
		}
		if strings.ContainsRune("^!+#", rune(c)) {
			return nil, fmt.Errorf("modifier keys (%q) aren't supported in %q", string(c), s)
		}
		key := string(c)
		if c == ' ' {
			key = "space"
		}
		out = append(out, KeyEvent{Key: strings.ToLower(key), Action: "tap", Count: 1})
		i++
	}
	return out, nil
}
