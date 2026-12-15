package datatable

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// FormulaErrorLabel is what a broken formula cell shows in the grid and in
// CLI output. The underlying CSV row is never rewritten to record the error.
const FormulaErrorLabel = "#ERR"

// fval is the tiny value subset the safe formula language evaluates to: a
// number, a text string, or a boolean. There is no object, array, function
// reference or side channel.
type fval struct {
	num    float64
	str    string
	isNum  bool
	isBool bool
	truth  bool
}

// ---- tokenizer ----

type tokKind int

const (
	tEOF tokKind = iota
	tNumber
	tString
	tIdent
	tField
	tOp
	tLParen
	tRParen
	tComma
)

type token struct {
	kind tokKind
	text string
	num  float64
}

// tokenize splits a formula expression into the grammar's tokens. It
// rejects unterminated strings and field references instead of silently
// guessing, so a malformed expression fails closed as #ERR.
func tokenize(expr string) ([]token, error) {
	var toks []token
	s := expr
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '{':
			end := strings.IndexByte(s[i+1:], '}')
			if end < 0 {
				return nil, errors.New("字段引用未闭合: {…}")
			}
			name := strings.TrimSpace(s[i+1 : i+1+end])
			if name == "" {
				return nil, errors.New("字段名为空")
			}
			toks = append(toks, token{kind: tField, text: name})
			i += end + 2
		case c == '"':
			var b strings.Builder
			j := i + 1
			closed := false
			for j < len(s) {
				if s[j] == '"' {
					if j+1 < len(s) && s[j+1] == '"' {
						b.WriteByte('"')
						j += 2
						continue
					}
					closed = true
					j++
					break
				}
				b.WriteByte(s[j])
				j++
			}
			if !closed {
				return nil, errors.New("字符串未闭合")
			}
			toks = append(toks, token{kind: tString, text: b.String()})
			i = j
		case c >= '0' && c <= '9' || c == '.' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9':
			j := i
			digits := 0
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
				digits++
			}
			if j < len(s) && s[j] == '.' {
				j++
				for j < len(s) && s[j] >= '0' && s[j] <= '9' {
					j++
					digits++
				}
			}
			if digits == 0 {
				return nil, fmt.Errorf("非法数字: %q", s[i:])
			}
			f, err := strconv.ParseFloat(s[i:j], 64)
			if err != nil {
				return nil, err
			}
			toks = append(toks, token{kind: tNumber, num: f, text: s[i:j]})
			i = j
		case isIdentStart(c):
			j := i
			for j < len(s) && isIdentPart(s[j]) {
				j++
			}
			toks = append(toks, token{kind: tIdent, text: s[i:j]})
			i = j
		case c == '(':
			toks = append(toks, token{kind: tLParen, text: "("})
			i++
		case c == ')':
			toks = append(toks, token{kind: tRParen, text: ")"})
			i++
		case c == ',':
			toks = append(toks, token{kind: tComma, text: ","})
			i++
		case c == '>' || c == '<' || c == '=' || c == '!':
			if i+1 < len(s) && s[i+1] == '=' {
				toks = append(toks, token{kind: tOp, text: s[i : i+2]})
				i += 2
			} else {
				toks = append(toks, token{kind: tOp, text: string(c)})
				i++
			}
		case c == '+' || c == '-' || c == '*' || c == '/':
			toks = append(toks, token{kind: tOp, text: string(c)})
			i++
		default:
			return nil, fmt.Errorf("非法字符: %q", string(c))
		}
	}
	return toks, nil
}

func isIdentStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || c >= '0' && c <= '9'
}

// ---- syntax tree ----

type astKind int

const (
	nNum astKind = iota
	nStr
	nField
	nCall
	nBin
)

type ast struct {
	kind  astKind
	num   float64
	str   string
	field string
	fn    string
	args  []*ast
	left  *ast
	right *ast
	op    string
}

type parser struct {
	toks []token
	i    int
}

func parseExpression(expr string) (*ast, error) {
	toks, err := tokenize(expr)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	node, err := p.parseComparison()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tEOF {
		return nil, fmt.Errorf("表达式末尾多余内容: %q", p.peek().text)
	}
	return node, nil
}

func (p *parser) peek() token {
	if p.i >= len(p.toks) {
		return token{kind: tEOF}
	}
	return p.toks[p.i]
}

func (p *parser) next() token {
	t := p.peek()
	if p.i < len(p.toks) {
		p.i++
	}
	return t
}

func (p *parser) parseComparison() (*ast, error) {
	left, err := p.parseAdd()
	if err != nil {
		return nil, err
	}
	for op := p.peek(); op.kind == tOp && (op.text == ">" || op.text == "<" ||
		op.text == ">=" || op.text == "<=" || op.text == "==" || op.text == "!="); op = p.peek() {
		p.next()
		right, err := p.parseAdd()
		if err != nil {
			return nil, err
		}
		left = &ast{kind: nBin, op: op.text, left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseAdd() (*ast, error) {
	left, err := p.parseMul()
	if err != nil {
		return nil, err
	}
	for op := p.peek(); op.kind == tOp && (op.text == "+" || op.text == "-"); op = p.peek() {
		p.next()
		right, err := p.parseMul()
		if err != nil {
			return nil, err
		}
		left = &ast{kind: nBin, op: op.text, left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseMul() (*ast, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for op := p.peek(); op.kind == tOp && (op.text == "*" || op.text == "/"); op = p.peek() {
		p.next()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = &ast{kind: nBin, op: op.text, left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseUnary() (*ast, error) {
	if op := p.peek(); op.kind == tOp && op.text == "-" {
		p.next()
		inner, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &ast{kind: nBin, op: "*", left: inner, right: &ast{kind: nNum, num: -1}}, nil
	}
	return p.parsePrimary()
}

func (p *parser) parsePrimary() (*ast, error) {
	t := p.peek()
	switch t.kind {
	case tNumber:
		p.next()
		return &ast{kind: nNum, num: t.num}, nil
	case tString:
		p.next()
		return &ast{kind: nStr, str: t.text}, nil
	case tField:
		p.next()
		return &ast{kind: nField, field: t.text}, nil
	case tLParen:
		p.next()
		node, err := p.parseComparison()
		if err != nil {
			return nil, err
		}
		if p.next().kind != tRParen {
			return nil, errors.New("缺少右括号 )")
		}
		return node, nil
	case tIdent:
		p.next()
		if p.peek().kind != tLParen {
			return nil, fmt.Errorf("未知标识符: %q", t.text)
		}
		p.next()
		call := &ast{kind: nCall, fn: strings.ToLower(t.text)}
		if p.peek().kind != tRParen {
			for {
				arg, err := p.parseComparison()
				if err != nil {
					return nil, err
				}
				call.args = append(call.args, arg)
				if p.peek().kind == tComma {
					p.next()
					continue
				}
				break
			}
		}
		if p.next().kind != tRParen {
			return nil, errors.New("函数参数缺少右括号 )")
		}
		return call, nil
	default:
		return nil, fmt.Errorf("意外的标记: %q", t.text)
	}
}

// ---- compiled cache and evaluation ----

type compiledFormula struct {
	root *ast
	err  error
}

func (t *Table) compiledFormula(col int) *compiledFormula {
	if t.formulaCache == nil {
		t.formulaCache = map[int]*compiledFormula{}
	}
	c, ok := t.formulaCache[col]
	if !ok {
		c = &compiledFormula{}
		root, err := parseExpression(t.Fields[col].Expression)
		c.root, c.err = root, err
		t.formulaCache[col] = c
	}
	return c
}

type evalState struct {
	t        *Table
	row      []string
	visiting map[string]bool
}

// EvalFormula computes the display value of a formula column for one row.
// A non-nil error means the cell renders FormulaErrorLabel; the CSV row
// itself is never modified to record the failure.
func (t *Table) EvalFormula(col int, row []string) (string, error) {
	if col < 0 || col >= len(t.Fields) || t.Fields[col].Type != TypeFormula {
		return "", errors.New("不是公式列")
	}
	c := t.compiledFormula(col)
	if c.err != nil {
		return "", c.err
	}
	st := &evalState{t: t, row: row, visiting: map[string]bool{t.Fields[col].Name: true}}
	v, err := st.eval(c.root)
	if err != nil {
		return "", err
	}
	return formatValue(v), nil
}

func (s *evalState) eval(n *ast) (fval, error) {
	switch n.kind {
	case nNum:
		return fval{num: n.num, isNum: true}, nil
	case nStr:
		return fval{str: n.str}, nil
	case nField:
		return s.evalField(n.field)
	case nBin:
		return s.evalBin(n)
	case nCall:
		return s.evalCall(n)
	}
	return fval{}, errors.New("未知表达式节点")
}

func (s *evalState) evalField(name string) (fval, error) {
	ci := s.t.ColumnIndex(name)
	if ci < 0 {
		return fval{}, fmt.Errorf("未知字段: %s", name)
	}
	f := s.t.Fields[ci]
	if f.Type == TypeFormula {
		if s.visiting[f.Name] {
			return fval{}, fmt.Errorf("循环引用: %s", f.Name)
		}
		s.visiting[f.Name] = true
		defer delete(s.visiting, f.Name)
		c := s.t.compiledFormula(ci)
		if c.err != nil {
			return fval{}, c.err
		}
		return s.eval(c.root)
	}
	raw := ""
	if f.Type != TypeFormula {
		if p := s.t.physicalIndex(ci); p < len(s.row) {
			raw = s.row[p]
		}
	}
	return fval{str: raw}, nil
}

func (s *evalState) evalBin(n *ast) (fval, error) {
	if n.op == "==" || n.op == "!=" || n.op == ">" || n.op == "<" || n.op == ">=" || n.op == "<=" {
		a, err := s.eval(n.left)
		if err != nil {
			return fval{}, err
		}
		b, err := s.eval(n.right)
		if err != nil {
			return fval{}, err
		}
		c := cmpVals(a, b)
		truth := false
		switch n.op {
		case "==":
			truth = c == 0
		case "!=":
			truth = c != 0
		case ">":
			truth = c > 0
		case "<":
			truth = c < 0
		case ">=":
			truth = c >= 0
		case "<=":
			truth = c <= 0
		}
		return fval{isBool: true, truth: truth}, nil
	}
	a, err := s.eval(n.left)
	if err != nil {
		return fval{}, err
	}
	b, err := s.eval(n.right)
	if err != nil {
		return fval{}, err
	}
	switch n.op {
	case "+":
		an, aerr := numOr(a)
		bn, berr := numOr(b)
		if aerr == nil && berr == nil {
			return fval{num: an + bn, isNum: true}, nil
		}
		return fval{str: strVal(a) + strVal(b)}, nil
	case "-", "*", "/":
		an, err := numOr(a)
		if err != nil {
			return fval{}, err
		}
		bn, err := numOr(b)
		if err != nil {
			return fval{}, err
		}
		switch n.op {
		case "-":
			return fval{num: an - bn, isNum: true}, nil
		case "*":
			return fval{num: an * bn, isNum: true}, nil
		case "/":
			if bn == 0 {
				return fval{}, errors.New("除以零")
			}
			return fval{num: an / bn, isNum: true}, nil
		}
	}
	return fval{}, fmt.Errorf("未知运算: %s", n.op)
}

func (s *evalState) evalCall(n *ast) (fval, error) {
	switch n.fn {
	case "round":
		if len(n.args) < 1 || len(n.args) > 2 {
			return fval{}, errors.New("round 需要 1 或 2 个参数")
		}
		x, err := numOrArg(s, n.args[0])
		if err != nil {
			return fval{}, err
		}
		decimals := 0
		if len(n.args) == 2 {
			d, err := numOrArg(s, n.args[1])
			if err != nil {
				return fval{}, err
			}
			decimals = int(math.Round(d))
		}
		p := math.Pow10(decimals)
		return fval{num: math.Round(x*p) / p, isNum: true}, nil
	case "if":
		if len(n.args) != 3 {
			return fval{}, errors.New("if 需要 3 个参数: if(条件, 真值, 假值)")
		}
		cond, err := s.eval(n.args[0])
		if err != nil {
			return fval{}, err
		}
		branch := n.args[2]
		if truthy(cond) {
			branch = n.args[1]
		}
		return s.eval(branch)
	case "contains":
		if len(n.args) != 2 {
			return fval{}, errors.New("contains 需要 2 个参数: contains(文本, 子串)")
		}
		a, err := s.eval(n.args[0])
		if err != nil {
			return fval{}, err
		}
		b, err := s.eval(n.args[1])
		if err != nil {
			return fval{}, err
		}
		truth := strings.Contains(strings.ToLower(strVal(a)), strings.ToLower(strVal(b)))
		return fval{isBool: true, truth: truth}, nil
	case "date":
		switch len(n.args) {
		case 0:
			return fval{str: time.Now().Format("2006-01-02")}, nil
		case 1:
			v, err := s.eval(n.args[0])
			if err != nil {
				return fval{}, err
			}
			parsed, ok := parseDate(strings.TrimSpace(strVal(v)))
			if !ok {
				return fval{}, fmt.Errorf("无法解析日期: %q", strVal(v))
			}
			return fval{str: parsed.Format("2006-01-02")}, nil
		default:
			return fval{}, errors.New("date 最多 1 个参数")
		}
	}
	return fval{}, fmt.Errorf("未知函数: %s", n.fn)
}

func numOrArg(s *evalState, n *ast) (float64, error) {
	v, err := s.eval(n)
	if err != nil {
		return 0, err
	}
	return numOr(v)
}

func numOr(v fval) (float64, error) {
	if v.isNum {
		return v.num, nil
	}
	if f, err := strconv.ParseFloat(strings.TrimSpace(v.str), 64); err == nil {
		return f, nil
	}
	return 0, fmt.Errorf("需要数字: %q", v.str)
}

func strVal(v fval) string {
	switch {
	case v.isBool:
		if v.truth {
			return "true"
		}
		return "false"
	case v.isNum:
		return formatNum(v.num)
	default:
		return v.str
	}
}

func cmpVals(a, b fval) int {
	an, aerr := numOr(a)
	bn, berr := numOr(b)
	if aerr == nil && berr == nil {
		switch {
		case an < bn:
			return -1
		case an > bn:
			return 1
		}
		return 0
	}
	return strings.Compare(strings.ToLower(strVal(a)), strings.ToLower(strVal(b)))
}

func truthy(v fval) bool {
	if v.isBool {
		return v.truth
	}
	if v.isNum {
		return v.num != 0
	}
	switch strings.ToLower(strings.TrimSpace(v.str)) {
	case "true", "yes", "是", "1":
		return true
	}
	return false
}

func formatValue(v fval) string {
	switch {
	case v.isBool:
		if v.truth {
			return "true"
		}
		return "false"
	case v.isNum:
		return formatNum(v.num)
	default:
		return v.str
	}
}

func formatNum(f float64) string {
	if math.Trunc(f) == f {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}
