package scpfs

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"
	"panessh/internal/remote/sshtest"
)

func fakeDocker(t *testing.T, root string) *ssh.Client {
	t.Helper()
	bin := t.TempDir()
	scripts := map[string]string{
		"sudo": `[ "$1" = -n ] && shift
[ "$1" = docker ] || exit 99
export FROM_SUDO=yes
exec "$@"`,
		"docker": `[ "$1" = exec ] && [ "$2" = -i ] && [ "$4" = sh ] && [ "$5" = -c ] && [ "$#" = 8 ] || exit 99
case "$3" in
  "space and ' quote") [ -z "$FROM_SUDO" ] || exit 99 ;;
  elevated) [ "$FROM_SUDO" = yes ] || exit 99 ;;
  noshell) echo 'OCI runtime exec failed: exec: "sh": executable file not found in $PATH' >&2; exit 127 ;;
  badencoding) case "$8" in *backslash*) printf altered; exit 0 ;; esac ;;
  *) exit 99 ;;
esac
if [ -e .stopped ]; then
  echo 'Error response from daemon: container is not running' >&2
  exit 1
fi
exec /bin/sh -c "$6" "$7" "$8"`,
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	run := sshtest.ShellExec(root)
	return dialExec(t, func(ch ssh.Channel, cmd string) int {
		return run(ch, "PATH="+quote(bin)+":$PATH "+cmd)
	})
}
