package p

import (
	"errors"
	"strconv"
)

type parser struct {
	toks []string
	pos  int
}

// Eval computes an integer expression with + - * / and parentheses.
func Eval(expr string) (int, error) {
	toks, err := Tokenize(expr)
	if err != nil {
		return 0, err
	}
	p := &parser{toks: toks}
	v, err := p.sum()
	if err == nil && p.pos != len(toks) {
		return 0, errors.New("trailing input")
	}
	return v, err
}

func (p *parser) peek(ops ...string) (string, bool) {
	if p.pos >= len(p.toks) {
		return "", false
	}
	for _, o := range ops {
		if p.toks[p.pos] == o {
			return o, true
		}
	}
	return "", false
}

func (p *parser) factor() (int, error) {
	if p.pos >= len(p.toks) {
		return 0, errors.New("unexpected end")
	}
	t := p.toks[p.pos]
	p.pos++
	switch t {
	case "(":
		v, err := p.sum()
		if err != nil {
			return 0, err
		}
		if _, ok := p.peek(")"); !ok {
			return 0, errors.New("missing )")
		}
		p.pos++
		return v, nil
	case "-":
		v, err := p.factor()
		return -v, err
	}
	return strconv.Atoi(t)
}

func (p *parser) product() (int, error) {
	v, err := p.factor()
	for err == nil {
		op, ok := p.peek("*", "/")
		if !ok {
			break
		}
		p.pos++
		var r int
		if r, err = p.factor(); err != nil {
			return 0, err
		}
		if op == "*" {
			v *= r
		} else if r == 0 {
			return 0, errors.New("division by zero")
		} else {
			v /= r
		}
	}
	return v, err
}

func (p *parser) sum() (int, error) {
	v, err := p.product()
	for err == nil {
		op, ok := p.peek("+", "-")
		if !ok {
			break
		}
		p.pos++
		var r int
		if r, err = p.product(); err != nil {
			return 0, err
		}
		if op == "+" {
			v += r
		} else {
			v -= r
		}
	}
	return v, err
}
