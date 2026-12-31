package policy

import (
	"strings"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/syntax"
)

// The shell evaluates more than it shows. An array index is arithmetic, and
// arithmetic expands the text it is given again: [[ 'a[$(id)]' -eq 0 ]] runs
// id, quoted as it is, and so does a variable that holds the text.

// hiddenCommand reports whether literal text holds a command substitution,
// which runs once the text is evaluated.
func hiddenCommand(s string) bool {
	return strings.Contains(s, "$(") || strings.Contains(s, "`")
}

// unquoted is the text of a '…' or $'…' string, the escapes of the latter
// resolved.
func unquoted(n *syntax.SglQuoted) (string, bool) {
	if !n.Dollar || !strings.Contains(n.Value, `\`) {
		return n.Value, true
	}
	s, err := expand.Literal(nil, &syntax.Word{Parts: []syntax.WordPart{n}})
	if err != nil {
		return n.Value, false
	}
	return s, true
}

// arith grades what evaluating a test or an arithmetic expression runs.
func (e *shellEnv) arith(n syntax.Node) partial {
	g := e.nested(n)
	syntax.Walk(n, func(node syntax.Node) bool {
		text := ""
		switch s := node.(type) {
		case *syntax.CmdSubst, *syntax.ProcSubst:
			return false // graded by nested
		case *syntax.Lit:
			text = s.Value
		case *syntax.SglQuoted:
			text, _ = unquoted(s)
		}
		if hiddenCommand(text) {
			g = better(g, unk("command in an expression"))
		}
		return true
	})
	return g
}

// param grades the parts of a ${…} other than its default word.
func (e *shellEnv) param(n *syntax.ParamExp) partial {
	var g partial
	if n.Index != nil {
		g = better(g, e.arith(n.Index))
	}
	if n.Slice != nil {
		for _, x := range []syntax.ArithmExpr{n.Slice.Offset, n.Slice.Length} {
			if x != nil {
				g = better(g, e.arith(x))
			}
		}
	}
	if n.Repl != nil {
		for _, w := range []*syntax.Word{n.Repl.Orig, n.Repl.With} {
			if w != nil {
				g = better(g, e.word(w).subst)
			}
		}
	}
	if n.Exp == nil {
		return g
	}
	switch n.Exp.Op {
	case syntax.AssignUnset, syntax.AssignUnsetOrNull:
		// ${NAME:=value} sets NAME.
		if n.Param != nil && dangerVar(n.Param.Value) {
			g = better(g, unk("environment"))
		}
		g = better(g, e.assigned(n.Exp.Word))
	case syntax.OtherParamOps:
		// ${NAME@P} expands the value again, as a prompt.
		if n.Exp.Word != nil && n.Exp.Word.Lit() == "P" {
			g = better(g, unk("prompt expansion"))
		}
	}
	return g
}

// assigned grades a word that a variable is set to: what expanding it runs,
// and text that would run a command once an expression evaluates it.
func (e *shellEnv) assigned(w *syntax.Word) partial {
	if w == nil {
		return partial{}
	}
	g := e.word(w).subst
	syntax.Walk(w, func(node syntax.Node) bool {
		text := ""
		switch s := node.(type) {
		case *syntax.CmdSubst, *syntax.ProcSubst:
			return false
		case *syntax.Lit:
			text = s.Value
		case *syntax.SglQuoted:
			text, _ = unquoted(s)
		}
		// A lone $ may be the first half, the rest added by another one.
		if strings.ContainsAny(text, "$`") {
			g = better(g, unk("command in a value"))
		}
		return true
	})
	return g
}

// assigns grades assignments, those of declare, export and local included.
func (e *shellEnv) assigns(as []*syntax.Assign) partial {
	var g partial
	for _, a := range as {
		if a == nil {
			continue
		}
		if a.Naked && a.Name == nil {
			g = better(g, e.declared(a.Value))
			continue
		}
		if a.Name != nil && dangerVar(a.Name.Value) {
			g = better(g, unk("environment"))
		}
		if a.Index != nil {
			g = better(g, e.arith(a.Index))
		}
		g = better(g, e.assigned(a.Value))
		if a.Array == nil {
			continue
		}
		for _, el := range a.Array.Elems {
			if el.Index != nil {
				g = better(g, e.arith(el.Index))
			}
			g = better(g, e.assigned(el.Value))
		}
	}
	return g
}

// declared grades an argument of declare and the like that the parser did
// not read as an assignment: an option, or a word that turns into one when
// it is expanded.
func (e *shellEnv) declared(w *syntax.Word) partial {
	a := e.word(w)
	if a.ok && len(a.text) > 1 && (a.text[0] == '-' || a.text[0] == '+') && !strings.ContainsAny(a.text, `n\`) {
		return a.subst
	}
	// -n makes a name stand for another variable, PATH for one.
	return better(a.subst, unk("environment"))
}
