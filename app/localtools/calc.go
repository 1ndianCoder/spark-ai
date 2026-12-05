package localtools

// Exact maths for small models: plain arithmetic in a message ("(9+9)/2", "what's 15% of
// 80", "3^4", "sqrt(144)") is worked out here and handed to the model, which then only has
// to explain it.

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	pctOf    = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*%\s*of\s*(\d+(?:\.\d+)?)`)
	mathLike = regexp.MustCompile(`[\d)]\s*[-+*/x×÷^%]\s*[\d(]|sqrt\s*\(|\d\s*%\s*of\s*\d`)
	exprRe   = regexp.MustCompile(`(?i)(?:sqrt\s*)?[\d(.][\d\s.+\-*/x×÷^%()sqrt]*[\d)]`)
)

type parser struct {
	s   string
	pos int
}

func (p *parser) peek() byte {
	for p.pos < len(p.s) && p.s[p.pos] == ' ' {
		p.pos++
	}
	if p.pos < len(p.s) {
		return p.s[p.pos]
	}
	return 0
}

func (p *parser) expr() (float64, error) {
	v, err := p.term()
	for err == nil {
		switch p.peek() {
		case '+':
			p.pos++
			var r float64
			r, err = p.term()
			v += r
		case '-':
			p.pos++
			var r float64
			r, err = p.term()
			v -= r
		default:
			return v, nil
		}
	}
	return v, err
}

func (p *parser) term() (float64, error) {
	v, err := p.power()
	for err == nil {
		switch p.peek() {
		case '*':
			p.pos++
			var r float64
			r, err = p.power()
			v *= r
		case '/':
			p.pos++
			var r float64
			r, err = p.power()
			if r == 0 {
				return 0, fmt.Errorf("divide by zero")
			}
			v /= r
		default:
			return v, nil
		}
	}
	return v, err
}

func (p *parser) power() (float64, error) {
	v, err := p.unary()
	if err == nil && p.peek() == '^' {
		p.pos++
		r, err := p.power()
		return math.Pow(v, r), err
	}
	return v, err
}

func (p *parser) unary() (float64, error) {
	if p.peek() == '-' {
		p.pos++
		v, err := p.unary()
		return -v, err
	}
	if strings.HasPrefix(p.s[p.pos:], "sqrt") {
		p.pos += 4
		v, err := p.atom()
		return math.Sqrt(v), err
	}
	return p.atom()
}

func (p *parser) atom() (float64, error) {
	if p.peek() == '(' {
		p.pos++
		v, err := p.expr()
		if p.peek() != ')' {
			return 0, fmt.Errorf("missing )")
		}
		p.pos++
		return v, err
	}
	start := p.pos
	for p.pos < len(p.s) && (p.s[p.pos] >= '0' && p.s[p.pos] <= '9' || p.s[p.pos] == '.') {
		p.pos++
	}
	if start == p.pos {
		return 0, fmt.Errorf("expected a number")
	}
	v, err := strconv.ParseFloat(p.s[start:p.pos], 64)
	if p.peek() == '%' { // 50% = 0.5
		p.pos++
		v /= 100
	}
	return v, err
}

func eval(e string) (float64, bool) {
	e = strings.NewReplacer("×", "*", "÷", "/", "x", "*", "X", "*").Replace(strings.ToLower(e))
	p := &parser{s: e}
	v, err := p.expr()
	if err != nil || p.peek() != 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func show(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatFloat(v, 'f', 0, 64)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// Calc returns a note with the exact answers to any arithmetic in the message ("" if none).
func Calc(message string) string {
	if !mathLike.MatchString(message) {
		return ""
	}
	var lines []string
	msg := pctOf.ReplaceAllStringFunc(message, func(m string) string {
		s := pctOf.FindStringSubmatch(m)
		a, _ := strconv.ParseFloat(s[1], 64)
		b, _ := strconv.ParseFloat(s[2], 64)
		lines = append(lines, fmt.Sprintf("%s%% of %s = %s", s[1], s[2], show(a/100*b)))
		return " "
	})
	for _, e := range exprRe.FindAllString(msg, 5) {
		e = strings.TrimSpace(e)
		if !regexp.MustCompile(`[-+*/x×÷^%]|sqrt`).MatchString(e) {
			continue
		}
		if v, ok := eval(e); ok {
			lines = append(lines, fmt.Sprintf("%s = %s", e, show(v)))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "Exact results, worked out by a calculator (use these numbers; don't redo the arithmetic yourself):\n" + strings.Join(lines, "\n")
}
