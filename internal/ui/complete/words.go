package complete

import (
	"strings"
	"sync"

	"github.com/egoist/mygo/ui/editor"
)

// keywords are the words of a language that stand by themselves in its code,
// builtins the names it has without importing any.
var keywords = map[string]string{
	"Python": "False None True and as assert async await break class continue def del elif else except finally for from global if import in is lambda match nonlocal not or pass raise return try while with yield",
	"Go":     "break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var nil true false iota",
	"JavaScript": "async await break case catch class const continue debugger default delete do else export extends false finally for from function if import in instanceof let new null of return static super " +
		"switch this throw true try typeof undefined var void while yield",
	"TypeScript": "abstract any as async await boolean break case catch class const continue declare default delete do else enum export extends false finally for from function if implements import in instanceof " +
		"interface keyof let namespace never new null number of private protected public readonly return static string super switch this throw true try type typeof undefined unknown var void while yield",
	"C": "auto break case char const continue default do double else enum extern float for goto if inline int long register return short signed sizeof static struct switch typedef union unsigned void volatile while NULL",
	"C++": "auto bool break case catch char class const constexpr continue default delete do double else enum explicit extern false float for friend if inline int long mutable namespace new noexcept nullptr operator " +
		"override private protected public return short signed sizeof static static_cast struct switch template this throw true try typedef typename union unsigned using virtual void volatile while",
	"Java": "abstract assert boolean break byte case catch char class const continue default do double else enum extends false final finally float for if implements import instanceof int interface long new null " +
		"package private protected public record return short static super switch synchronized this throw throws true try var void volatile while",
	"Rust": "as async await break const continue crate dyn else enum extern false fn for if impl in let loop match mod move mut pub ref return self Self static struct super trait true type unsafe use where while",
	"Shell": "case do done elif else esac exit export fi for function if in local return select shift source then trap unset until while alias cat cd chmod chown cp curl cut date df du echo env eval exec find grep " +
		"head kill ln ls mkdir mv nohup ps printf pwd read rm rsync sed set sleep sort ssh sudo tail tar tee test tmux touch tr uniq wait wc which xargs",
	"Lua":        "and break do else elseif end false for function goto if in local nil not or repeat return then true until while",
	"SQL":        "SELECT FROM WHERE INSERT INTO VALUES UPDATE SET DELETE CREATE TABLE ALTER DROP INDEX JOIN LEFT RIGHT INNER OUTER ON GROUP BY ORDER HAVING LIMIT OFFSET DISTINCT UNION AND OR NOT NULL IS IN LIKE BETWEEN EXISTS PRIMARY KEY FOREIGN REFERENCES DEFAULT",
	"R":          "break else FALSE for function if in Inf library NA next NULL repeat return TRUE while",
	"Dockerfile": "ADD ARG CMD COPY ENTRYPOINT ENV EXPOSE FROM HEALTHCHECK LABEL RUN SHELL STOPSIGNAL USER VOLUME WORKDIR",
}

var builtins = map[string]map[editor.CompletionKind]string{
	"Python": {
		editor.CompletionFunction: "abs all any ascii bin breakpoint callable chr compile delattr dir divmod enumerate eval exec filter format getattr globals hasattr hash help hex id input isinstance issubclass iter len " +
			"locals map max min next oct open ord pow print range repr reversed round setattr sorted sum super vars zip",
		editor.CompletionType: "bool bytearray bytes classmethod complex dict float frozenset int list memoryview object property set slice staticmethod str tuple type " +
			"Exception ArithmeticError AssertionError AttributeError FileNotFoundError ImportError IndexError KeyError KeyboardInterrupt ModuleNotFoundError NotImplementedError OSError RuntimeError StopIteration TypeError ValueError ZeroDivisionError",
	},
	"Go": {
		editor.CompletionFunction: "append cap clear close complex copy delete imag len make max min new panic print println real recover",
		editor.CompletionType:     "any bool byte comparable complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr",
	},
	"JavaScript": {editor.CompletionVariable: "Array Boolean Date Error JSON Map Math Number Object Promise RegExp Set String console document globalThis window"},
	"TypeScript": {editor.CompletionVariable: "Array Boolean Date Error JSON Map Math Number Object Partial Promise Record RegExp Set String console document globalThis window"},
}

// snippets are templates by what is typed for them.
var snippets = map[string]map[string]string{
	"Python": {
		"main": "if __name__ == \"__main__\":\n    ${0}",
	},
}

var (
	wordsMu sync.Mutex
	wordsOf = map[string][]editor.Completion{}
)

// words are the completions a language has of itself.
func words(lang string) []editor.Completion {
	wordsMu.Lock()
	defer wordsMu.Unlock()
	if w, ok := wordsOf[lang]; ok {
		return w
	}
	out := Snippets(lang)
	for _, w := range strings.Fields(keywords[lang]) {
		out = append(out, editor.Completion{Label: w, Kind: editor.CompletionKeyword})
	}
	for _, k := range []editor.CompletionKind{editor.CompletionFunction, editor.CompletionType, editor.CompletionVariable} {
		for _, w := range strings.Fields(builtins[lang][k]) {
			out = append(out, editor.Completion{Label: w, Kind: k})
		}
	}
	wordsOf[lang] = out
	return out
}

// Snippets are the templates of a language.
func Snippets(lang string) []editor.Completion {
	var out []editor.Completion
	for name, src := range snippets[lang] {
		s, err := editor.ParseSnippet(src)
		if err != nil {
			panic(err) // one of the above, which the tests parse
		}
		first, _, _ := strings.Cut(s.Text(), "\n")
		out = append(out, editor.Completion{Label: name, Detail: first, Kind: editor.CompletionSnippet, Snippet: s})
	}
	return out
}

// Imports are the modules that text, Python code, imports: their whole names,
// and the first parts of those, each once.
func Imports(text string) (modules, tops []string) {
	seen := map[string]bool{}
	add := func(m string) {
		m = strings.TrimSpace(m)
		m, _, _ = strings.Cut(m, " ") // import a as b
		if m == "" || m[0] == '.' || seen[m] {
			return
		}
		seen[m] = true
		modules = append(modules, m)
		if top, _, _ := strings.Cut(m, "."); !seen["\x00"+top] {
			seen["\x00"+top] = true
			tops = append(tops, top)
		}
	}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		line, _, _ = strings.Cut(line, "#")
		if rest, ok := strings.CutPrefix(line, "import "); ok {
			for m := range strings.SplitSeq(rest, ",") {
				add(m)
			}
		} else if rest, ok := strings.CutPrefix(line, "from "); ok {
			if m, _, ok := strings.Cut(rest, " import"); ok {
				add(m)
			}
		}
	}
	return modules, tops
}
