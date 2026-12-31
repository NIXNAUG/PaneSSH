package policy

import "testing"

// Commands that run or change more than they show are never run unasked.
func TestHiddenEffectsRequirePermission(t *testing.T) {
	e := NewEngine()
	outcome := func(cmd string) Outcome {
		g := e.Classify(Action{Where: Remote, Tool: "run_command", Command: cmd}, Scope{Home: "/home/user"})
		return e.Decide(ModeAsk, g, false).Outcome
	}
	for _, cmd := range []string{
		// Text an expression evaluates.
		`[[ 'a[$(id)]' -eq 0 ]]`, `[[ $'a[\x24(id)]' -eq 0 ]]`, "[ -v 'a[$(id)]' ]", "test -v 'a[`id`]'",
		`let 'a[$(id)]'`, `(( 'a[$(id)]' ))`, `x='a[$(id)]'; [[ $x -eq 0 ]]`, `x='a[$(id)]' ls`,
		`a='$'; b='(id)'; c="a[$a$b]"; [[ $c -eq 0 ]]`, `for x in 'a[$(id)]'; do [[ $x -eq 0 ]]; done`,
		// Substitutions in an index, a slice, a pattern or a loop.
		"a[$(rm x)]=1", "a=($(rm x))", "a=([$(rm x)]=1)", "basename ${a[$(rm x)]}", "basename ${x:$(rm x)}",
		"basename ${x/$(rm x)/}", "case a in $(rm x)) ls;; esac", "for ((i=$(rm x);;)); do ls; done", "basename ${x@P}",
		// Variables that decide what later commands run.
		`declare "PATH=/tmp"`, `export "PATH=/tmp"; ls`, "export $x; ls", "declare -n r=PATH; r=/tmp; ls",
		"declare 'a[$(id)]=1'", "for PATH in /tmp; do ls; done", "basename ${PATH:=/tmp}",
		"printf -v PATH %s /tmp; ls", `printf \-v PATH %s /tmp`, `printf $'\x2dv' PATH %s /tmp`,
		// Options.
		"lsof -Db/etc/x", "lsof -D u/etc/x", "sed -ni p /etc/hostname", "sed -Ei s/a/b/ /etc/hostname",
		"sed --in-pl s/a/b/ /etc/hostname", "sed ':a;e id' /etc/hostname", "sed 'b a;e id' /etc/hostname",
		"sed 'r /etc/shadow' /etc/hostname", "nginx -t -c /tmp/x", "nginx -t -g 'load_module /tmp/x.so;'",
		"service ../../tmp/x status", "service /tmp/x status", "service networking down status",
		// Secrets.
		"kubectl get secrets", "kubectl get pods,secret -o yaml", "kubectl describe secret/x",
		"cat /etc/ssh/ssh_host_rsa_key", "cat /etc/shadow-", "cat /etc/wireguard/wg0.conf", "cat /etc/kubernetes/admin.conf",
		"cat /etc/mysql/debian.cnf", "cat /www/server/panel/data/default.db", `cat $'/etc/sh\x61dow'`,
	} {
		if got := outcome(cmd); got != Ask {
			t.Errorf("%q: %s, want it to ask", cmd, got)
		}
	}
	for _, cmd := range []string{
		"if [[ $rc -eq 0 ]]; then echo ok; fi", "x=5; [[ $x -gt 3 ]] && ls", "arr=(a b c); ls", "declare -i n=5",
		"for ((i=0;i<3;i++)); do ls; done", "for i in 1 2; do ls /tmp; done", `printf '\n--- x ---\n'`,
		`awk -F$'\t' '{print $1}' /etc/hosts`, "sed -ne 5p /etc/hosts", "sed -E 's/a|b/c/' /etc/hosts",
		`sed ':a;N;$!ba;s/\n/ /g' /etc/hosts`, "nginx -t -c /etc/nginx/nginx.conf", "service nginx status",
		"kubectl get pods -n kube-system", "lsof -nP -iTCP -sTCP:LISTEN", "cat /etc/ssh/sshd_config",
		"cat /etc/ssh/ssh_host_rsa_key.pub",
	} {
		if got := outcome(cmd); got != Allow {
			t.Errorf("%q: %s, want it to run", cmd, got)
		}
	}
}
