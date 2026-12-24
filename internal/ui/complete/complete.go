// Package complete finds what may complete the code typed in the editor from
// the code itself: the names in the file and in the others open, and the words
// of its language.
package complete

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
)

// limit is the size of a text up to which its names are looked for.
const limit = 2 << 20

// Place is where in a text a completion is asked for.
type Place struct {
	// Start is where the word before the caret starts, Word that word.
	Start int
	Word  string
	// Dot is set after a dot, or an arrow or :: where the language has them,
	// and Of is the name before it, "" for another expression.
	Dot bool
	Of  string
	// Line and Col are where the word starts, in lines from 0 and in
	// characters.
	Line, Col int
	// Prose is set in a string, a comment or a number, which nothing
	// completes.
	Prose bool
}

// At is the place at the offset of text, code of the language l, nil for
// plain text.
func At(text string, offset int, l *editor.Language) Place {
	offset = max(0, min(offset, len(text)))
	start := offset
	for start > 0 {
		r, n := utf8.DecodeLastRuneInString(text[:start])
		if !wordRune(r) {
			break
		}
		start -= n
	}
	p := Place{Start: start, Word: text[start:offset], Line: strings.Count(text[:start], "\n")}
	line := strings.LastIndexByte(text[:start], '\n') + 1
	p.Col = utf8.RuneCountInString(text[line:start])
	before := strings.TrimRight(text[line:start], " \t")
	for _, sep := range []string{".", "->", "::"} {
		of, ok := strings.CutSuffix(before, sep)
		if !ok || sep != "." && !strings.Contains(" C C++ Rust PHP Java Kotlin Ruby ", " "+langName(l)+" ") {
			continue
		}
		of = strings.TrimSuffix(of, "?")
		p.Dot, p.Of = true, lastName(of)
		if p.Of != "" && p.Of[0] >= '0' && p.Of[0] <= '9' {
			p.Prose = true // the point of a number
		}
	}
	if p.Word != "" && p.Word[0] >= '0' && p.Word[0] <= '9' {
		p.Prose = true
	}
	if !p.Prose && l != nil && l.Tokenizer != nil {
		switch kindAt(text, offset, l.Tokenizer) {
		case editor.TokenString, editor.TokenComment, editor.TokenRegexp, editor.TokenEscape:
			p.Prose = true
		}
	}
	return p
}

func langName(l *editor.Language) string {
	if l == nil {
		return ""
	}
	return l.Name
}

func wordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// lastName is the name s ends with.
func lastName(s string) string {
	i := len(s)
	for i > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:i])
		if !wordRune(r) {
			break
		}
		i -= n
	}
	return s[i:]
}

// kindAt is the kind of the token the byte before offset is in.
func kindAt(text string, offset int, t editor.Tokenizer) editor.TokenKind {
	if len(text) > limit {
		return editor.TokenText
	}
	var state uint64
	var toks []editor.Token
	for start := 0; ; {
		end := strings.IndexByte(text[start:], '\n')
		line := text[start:]
		if end >= 0 {
			line = text[start : start+end]
		}
		toks, state = t.Tokenize(strings.TrimSuffix(line, "\r"), state, toks[:0])
		if end < 0 || offset <= start+end {
			at := offset - start - 1
			for _, k := range toks {
				if at < k.End {
					return k.Kind
				}
			}
			return editor.TokenText
		}
		start += end + 1
	}
}

// name is a name found in a text.
type name struct {
	text  string
	kind  editor.CompletionKind
	field bool   // after a dot
	of    string // the name before that dot
	line  int
}

// scan calls add with the names of text, code of the language l, in order,
// those in strings and comments left out.
func scan(text string, l *editor.Language, add func(name)) {
	if len(text) > limit {
		return
	}
	python := langName(l) == "Python"
	var state uint64
	var toks []editor.Token
	n := 0
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		toks = append(toks[:0], editor.Token{End: len(line)})
		if l != nil && l.Tokenizer != nil {
			toks, state = l.Tokenizer.Tokenize(line, state, toks[:0])
		}
		var last, before string // the names before
		from := 0
		for _, t := range toks {
			end := min(t.End, len(line))
			s := line[from:end]
			at := from
			from = end
			switch t.Kind {
			case editor.TokenString, editor.TokenComment, editor.TokenRegexp, editor.TokenEscape, editor.TokenNumber:
				last = ""
				continue
			}
			for i := 0; i < len(s); {
				r, size := utf8.DecodeRuneInString(s[i:])
				if !wordRune(r) {
					i += size
					continue
				}
				j := i
				for j < len(s) {
					r, size := utf8.DecodeRuneInString(s[j:])
					if !wordRune(r) {
						break
					}
					j += size
				}
				w := s[i:j]
				dot := at+i > 0 && line[at+i-1] == '.'
				before, last = last, w
				i = j
				if unicode.IsDigit(r) || utf8.RuneCountInString(w) < 2 {
					continue
				}
				m := name{text: w, field: dot, line: n}
				if dot {
					m.of = before
				}
				if t.Kind == editor.TokenKeyword {
					continue
				}
				m.kind = kindOf(w, before, t.Kind, dot, python)
				add(m)
			}
		}
		n++
	}
}

// kindOf is what the name w is, after the name before, colored as a token of
// kind k.
func kindOf(w, before string, k editor.TokenKind, dot, python bool) editor.CompletionKind {
	switch before {
	case "def", "func", "function", "fn", "fun":
		return editor.CompletionFunction
	case "class", "struct", "interface", "enum", "trait", "type":
		return editor.CompletionType
	case "import", "from", "package", "use":
		if python {
			return editor.CompletionModule
		}
	}
	caps := len(w) > 1 && strings.ToUpper(w) == w && strings.ToLower(w) != w
	switch k {
	case editor.TokenFunction:
		if dot {
			return editor.CompletionMethod
		}
		return editor.CompletionFunction
	case editor.TokenType:
		if !caps {
			return editor.CompletionType
		}
	case editor.TokenConstant:
		return editor.CompletionConstant
	}
	switch {
	case dot:
		return editor.CompletionField
	case caps:
		return editor.CompletionConstant
	}
	return editor.CompletionVariable
}

// Names are the completions the code itself gives at the place p of text:
// after a dot what follows the same name elsewhere, or for lack of any what
// follows others; else the names of the text, the closest first, then those
// of the texts others, and the words of the language l.
func Names(text string, p Place, l *editor.Language, others []string) []editor.Completion {
	if p.Prose {
		return nil
	}
	type found struct {
		editor.Completion
		far int
	}
	var same, any []found
	at := map[string]int{} // in any, then same, by name
	add := func(list *[]found, seen map[string]int, m name, far int) {
		if i, ok := seen[m.text]; ok {
			f := &(*list)[i]
			f.far = min(f.far, far)
			if f.Kind == editor.CompletionVariable || f.Kind == editor.CompletionField {
				f.Kind = m.kind
			}
			return
		}
		seen[m.text] = len(*list)
		*list = append(*list, found{editor.Completion{Label: m.text, Kind: m.kind}, far})
	}
	atSame := map[string]int{}
	// The word being typed is not a name yet.
	rest := text[:p.Start] + strings.Repeat(" ", len(p.Word)) + text[p.Start+len(p.Word):]
	self := p.Dot && (p.Of == "self" || p.Of == "this" || p.Of == "cls")
	scan(rest, l, func(m name) {
		far := m.line - p.Line
		if far < 0 {
			far = -far
		}
		switch {
		case p.Dot && (m.field && m.of == p.Of && p.Of != "" || self && m.kind == editor.CompletionFunction && !m.field):
			add(&same, atSame, m, far)
		case p.Dot == m.field:
			add(&any, at, m, far)
		}
	})
	if p.Dot && len(same) > 0 {
		any = same
	} else {
		for i, o := range others {
			scan(o, l, func(m name) {
				if p.Dot == m.field {
					add(&any, at, m, 1<<20+i)
				}
			})
		}
	}
	slices.SortStableFunc(any, func(a, b found) int { return cmp.Compare(a.far, b.far) })
	out := make([]editor.Completion, 0, len(any))
	for _, f := range any {
		out = append(out, f.Completion)
	}
	if !p.Dot {
		for _, w := range words(langName(l)) {
			if _, ok := at[w.Label]; !ok {
				out = append(out, w)
			}
		}
	}
	return out
}

// Offers reports whether names are offered as code of the language l is
// typed, at the place p: not in prose, nor for less than two characters where
// most of the text is values.
func Offers(l *editor.Language, p Place) bool {
	if p.Prose {
		return false
	}
	switch langName(l) {
	case "", "Markdown", "Diff":
		return false
	case "JSON", "YAML", "TOML", "HTML", "XML", "CSS", "SQL":
		return utf8.RuneCountInString(p.Word) > 1
	}
	return p.Word != "" || p.Dot
}
