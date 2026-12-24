package complete

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

var python = editor.LanguageNamed("Python")

// at is the place at the bar of text, and the text without it.
func at(text string, l *editor.Language) (string, Place) {
	i := strings.IndexByte(text, '|')
	text = text[:i] + text[i+1:]
	return text, At(text, i, l)
}

func labels(items []editor.Completion) (out []string) {
	for _, it := range items {
		out = append(out, it.Label)
	}
	return out
}

func TestAt(t *testing.T) {
	for _, c := range []struct {
		text  string
		word  string
		dot   bool
		of    string
		line  int
		col   int
		prose bool
	}{
		{"imp|", "imp", false, "", 0, 0, false},
		{"x = 1\n  np.ze|ros", "ze", true, "np", 1, 5, false},
		{"模型.训|", "训", true, "模型", 0, 3, false},
		{"f(x).sh|", "sh", true, "", 0, 5, false},
		{"self.|", "", true, "self", 0, 5, false},
		{"x = 'a wo|rd'", "wo", false, "", 0, 7, true},
		{"x = 1  # a wo|rd", "wo", false, "", 0, 11, true},
		{"\"\"\"doc\nmore wo|\n\"\"\"", "wo", false, "", 1, 5, true},
		{"x = 1.|", "", true, "1", 0, 6, true},
		{"x = 12|", "12", false, "", 0, 4, true},
		{"", "", false, "", 0, 0, false},
	} {
		if c.text == "" {
			c.text = "|"
		}
		_, p := at(c.text, python)
		if p.Word != c.word || p.Dot != c.dot || p.Of != c.of || p.Line != c.line || p.Col != c.col || p.Prose != c.prose {
			t.Errorf("%q is %+v", c.text, p)
		}
	}
	if _, p := at("p->ne|", editor.LanguageNamed("C")); !p.Dot || p.Of != "p" {
		t.Errorf("an arrow in C is %+v", p)
	}
	if _, p := at("def f() -> in|", python); p.Dot {
		t.Errorf("an arrow in Python is %+v", p)
	}
}

func TestNames(t *testing.T) {
	const code = `import numpy as np
LIMIT = 3
class Model:
    def fit(self, data_loader):
        self.epochs = 1  # comment_word
        np.zeros(3); print("string_word")
        |
def later(): pass
`
	text, p := at(code, python)
	got := Names(text, p, python, []string{"other_name = 1"})
	names := labels(got)
	for _, w := range []string{"data_loader", "Model", "LIMIT", "later", "np", "other_name", "return", "len", "main"} {
		if !slices.Contains(names, w) {
			t.Errorf("without %s: %v", w, names)
		}
	}
	for _, w := range []string{"comment_word", "string_word", "epochs", "zeros"} {
		if slices.Contains(names, w) {
			t.Errorf("with %s", w)
		}
	}
	if slices.Index(names, "data_loader") > slices.Index(names, "LIMIT") || slices.Index(names, "LIMIT") > slices.Index(names, "other_name") {
		t.Errorf("not the closest first: %v", names)
	}
	kind := func(w string) editor.CompletionKind { return got[slices.Index(names, w)].Kind }
	if kind("later") != editor.CompletionFunction || kind("Model") != editor.CompletionType || kind("LIMIT") != editor.CompletionConstant || kind("return") != editor.CompletionKeyword {
		t.Errorf("kinds %v %v %v %v", kind("later"), kind("Model"), kind("LIMIT"), kind("return"))
	}

	// After a dot: what follows the same name, the methods too for self.
	text, p = at(strings.Replace(code, "|", "self.|", 1), python)
	if got := labels(Names(text, p, python, nil)); !slices.Contains(got, "epochs") || !slices.Contains(got, "fit") || slices.Contains(got, "zeros") {
		t.Errorf("self. gives %v", got)
	}
	text, p = at(strings.Replace(code, "|", "np.|", 1), python)
	if got := labels(Names(text, p, python, nil)); !slices.Equal(got, []string{"zeros"}) {
		t.Errorf("np. gives %v", got)
	}
	// The word typed is not offered for itself.
	text, p = at("alpha = 1\nalp|", python)
	if got := labels(Names(text, p, python, nil)); slices.Contains(got, "alp") || got[0] != "alpha" {
		t.Errorf("a word typed gives %v", got[:3])
	}
}

func TestOffers(t *testing.T) {
	for _, c := range []struct {
		lang, text string
		want       bool
	}{
		{"Python", "i|", true}, {"Python", "a.|", true}, {"Python", "# i|", false}, {"Python", "|", false},
		{"YAML", "n|", false}, {"YAML", "na|", true}, {"Markdown", "word|", false}, {"", "word|", false},
	} {
		l := editor.LanguageNamed(c.lang)
		if _, p := at(c.text, l); Offers(l, p) != c.want {
			t.Errorf("%s %q offers %v", c.lang, c.text, !c.want)
		}
	}
}

func TestImports(t *testing.T) {
	modules, tops := Imports("import os, torch.nn as nn\nfrom ultralytics.data import x\n  import torch  # a\nfrom . import y\nfrom .z import w\nimported = 1\n")
	if !slices.Equal(modules, []string{"os", "torch.nn", "ultralytics.data", "torch"}) || !slices.Equal(tops, []string{"os", "torch", "ultralytics"}) {
		t.Errorf("imports %v, %v", modules, tops)
	}
}

// TestWords: the languages named exist, and their snippets parse.
func TestWords(t *testing.T) {
	for lang := range keywords {
		if editor.LanguageNamed(lang) == nil {
			t.Errorf("no language %s", lang)
		}
		if len(words(lang)) == 0 {
			t.Errorf("no words for %s", lang)
		}
	}
	for lang := range snippets {
		if len(Snippets(lang)) != len(snippets[lang]) {
			t.Errorf("snippets of %s", lang)
		}
	}
}
