package session

import (
	"testing"

	"panessh/internal/remote/shellhist"
)

func TestParseHistoryDump(t *testing.T) {
	mark := "@M"
	out := []byte("@M login /bin/zsh\n\n@M file zsh 30 /h/.zsh_history\n: 1700000000:0;ls\nno newline\n@M file bash 9999999 /h/.bash_history\npart\nmake\n\n")
	files, login := ParseHistoryDump(out, mark)
	if login != "/bin/zsh" || len(files) != 2 {
		t.Fatalf("login %q, files %d", login, len(files))
	}
	if string(files[0].Data) != ": 1700000000:0;ls\nno newline" || files[0].Shell != shellhist.Zsh || files[0].Cut {
		t.Fatalf("zsh file %+v", files[0])
	}
	if string(files[1].Data) != "part\nmake\n\n" || !files[1].Cut {
		t.Fatalf("bash file %+v", files[1])
	}
	// A line that only looks like a mark is the file's.
	files, _ = ParseHistoryDump([]byte("@M file sh 5 /h/.sh_history\n@Mx file\n@M bogus\n"), mark)
	if len(files) != 1 || string(files[0].Data) != "@Mx file\n" {
		t.Fatalf("fake mark %+v", files)
	}
}
