package p

import (
	"errors"
	"strconv"
)

// Eval computes an integer expression with + - * / and parentheses.
func Eval(expr string) (int, error) {
	var toks []string
	for i := 0; i < len(expr); {
		c := expr[i]
		switch {
		case c == ' ':
			i++
		case c >= '0' && c <= '9':
			j := i
			for j < len(expr) && expr[j] >= '0' && expr[j] <= '9' {
				j++
			}
			toks = append(toks, expr[i:j])
			i = j
		case c == '+' || c == '-' || c == '*' || c == '/' || c == '(' || c == ')':
			toks = append(toks, string(c))
			i++
		default:
			return 0, errors.New("bad character " + string(c))
		}
	}
	pos := 0
	var expr0, term, factor func() (int, error)
	factor = func() (int, error) {
		if pos >= len(toks) {
			return 0, errors.New("unexpected end")
		}
		t := toks[pos]
		pos++
		if t == "(" {
			v, err := expr0()
			if err != nil {
				return 0, err
			}
			if pos >= len(toks) || toks[pos] != ")" {
				return 0, errors.New("missing )")
			}
			pos++
			return v, nil
		}
		if t == "-" {
			v, err := factor()
			return -v, err
		}
		return strconv.Atoi(t)
	}
	term = func() (int, error) {
		v, err := factor()
		for err == nil && pos < len(toks) && (toks[pos] == "*" || toks[pos] == "/") {
			op := toks[pos]
			pos++
			var r int
			if r, err = factor(); err != nil {
				return 0, err
			}
			if op == "*" {
				v *= r
			} else {
				if r == 0 {
					return 0, errors.New("division by zero")
				}
				v /= r
			}
		}
		return v, err
	}
	expr0 = func() (int, error) {
		v, err := term()
		for err == nil && pos < len(toks) && (toks[pos] == "+" || toks[pos] == "-") {
			op := toks[pos]
			pos++
			var r int
			if r, err = term(); err != nil {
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
	v, err := expr0()
	if err == nil && pos != len(toks) {
		return 0, errors.New("trailing input")
	}
	return v, err
}
