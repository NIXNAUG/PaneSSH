package session

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"panessh/internal/remote/sshtest"
)

func knownAll(t *testing.T, ss ...*sshtest.Server) *KnownHosts {
	t.Helper()
	kh, err := OpenKnownHosts(filepath.Join(t.TempDir(), "known_hosts"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range ss {
		if err := kh.Add(s.Addr, s.HostKey.PublicKey()); err != nil {
			t.Fatal(err)
		}
	}
	return kh
}

func jumpCfg(kh *KnownHosts, bastion, target *sshtest.Server, bastionPW string) Config {
	bastion.DirectTCPIP = true
	return Config{
		Name: "db", ID: "db-id", Addr: target.Addr, User: "demo", Credentials: password("secret"), HostKey: kh.Callback(),
		Jumps: []Hop{{Name: "bastion-1", ID: "b1", Addr: bastion.Addr, User: "demo", Credentials: password(bastionPW), HostKey: kh.Callback()}},
	}
}

func TestJumpChainShellAndProgress(t *testing.T) {
	b, db := server(t), server(t)
	kh := knownAll(t, b, db)
	cfg := jumpCfg(kh, b, db, "secret")
	hops := make(chan string, 4)
	cfg.Progress = func(h string) { hops <- h }
	s := New(cfg, Options{AutoReconnect: true, Backoff: 20 * time.Millisecond}, 80, 24)
	defer s.Close()
	s.Start()
	waitState(t, s, Connected)
	if a, c := <-hops, <-hops; a != "bastion-1" || c != "db" {
		t.Fatalf("progress %q, %q", a, c)
	}
	if b.Tunnels() != 1 || db.Logins() != 1 || b.Logins() != 1 {
		t.Fatalf("tunnels %d, logins %d/%d", b.Tunnels(), b.Logins(), db.Logins())
	}
	s.Write([]byte("hi\r"))
	waitText(t, s, "you said: hi")
	// The middle hop drops: the whole chain is dialed again.
	b.Drop()
	waitFor(t, "reconnected through the chain", func() bool { st := s.Status(); return st.State == Connected && st.Connects == 2 })
	if b.Logins() != 2 || db.Logins() != 2 {
		t.Fatalf("after drop: logins %d/%d", b.Logins(), db.Logins())
	}
	if s.Status().Hop != "" {
		t.Errorf("hop %q after connecting", s.Status().Hop)
	}
}

func TestJumpErrorsNameTheHop(t *testing.T) {
	b, db := server(t), server(t)
	// A jump host refuses the password.
	_, err := Dial(context.Background(), jumpCfg(knownAll(t, b, db), b, db, "nope"))
	var he *HopError
	if !errors.As(err, &he) || he.Index != 0 || he.ID != "b1" || Classify(err) != KindAuth {
		t.Fatalf("bad jump password: %v", err)
	}
	// The target's key is unknown: asked for at the last hop, even though
	// the jump host is trusted; and a jump host's unknown key is not skipped.
	_, err = Dial(context.Background(), jumpCfg(knownAll(t, b), b, db, "secret"))
	var u *UnknownHostError
	if !errors.As(err, &he) || he.Index != 1 || !errors.As(err, &u) || u.Host != db.Addr {
		t.Fatalf("unknown target key: %v", err)
	}
	_, err = Dial(context.Background(), jumpCfg(knownAll(t, db), b, db, "secret"))
	if !errors.As(err, &he) || he.Index != 0 || !errors.As(err, &u) || u.Host != b.Addr {
		t.Fatalf("unknown jump key: %v", err)
	}
	// The target cannot be reached from the jump host.
	cfg := jumpCfg(knownAll(t, b, db), b, db, "secret")
	cfg.Addr = "127.0.0.1:1"
	_, err = Dial(context.Background(), cfg)
	if !errors.As(err, &he) || he.Index != 1 {
		t.Fatalf("unreachable target: %v", err)
	}
}
