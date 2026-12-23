package app

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"time"

	"panessh/internal/data/assets"
	"panessh/internal/data/localkeys"
	"panessh/internal/remote/netproxy"
	"panessh/internal/remote/session"
	"panessh/internal/secret/keychain"
)

// connectionNeedsSecrets checks metadata only; typed and agent credentials
// remain usable without requesting the local master key.
func (a *App) connectionNeedsSecrets(h assets.Host) bool {
	if a.unlocked() || !a.unlock.stored || isLocal(h.ID) {
		return false
	}
	if h.Startup || h.PreConnect {
		return true // its startup or pre-connect commands are read first
	}
	path, _ := a.store.JumpPath(h.ID)
	path = append(path, h)
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, hop := range path {
		switch hop.Auth {
		case assets.AuthKey:
			if !isTemp(hop.ID) {
				return true
			}
		case assets.AuthCredential:
			cr, ok := a.store.Credential(hop.CredentialID)
			if !ok || cr.Kind != assets.CredPassword || a.typed[keychain.Cred(cr.ID, keychain.Password)] == "" {
				return true
			}
		case assets.AuthPassword:
			if a.typed[keychain.Host(hop.ID, keychain.Password)] == "" {
				return true
			}
		}
		if px, ok := a.store.Proxy(hop.ProxyID); ok && px.User != "" {
			return true
		}
	}
	return false
}

// hostConfig is how to reach h, on its shared connection, logging in
// with creds: through its jump hosts, each logging in with its own
// credentials (typed ones held for c), and the proxy of the first hop.
func (a *App) hostConfig(h assets.Host, c *conn, creds func(context.Context) (session.Credentials, error)) session.Config {
	cfg := session.Config{
		Pool:        a.pool,
		Name:        h.Label(),
		ID:          h.ID,
		Addr:        h.Addr(),
		User:        h.User,
		HostKey:     a.known.Callback(),
		Dial:        a.p.Dial,
		Credentials: creds,
		Ask:         a.challengeAsker(c),
		PreConnect:  a.preConnect(h, c),
		Timeout:     time.Duration(h.ConnectTimeout) * time.Second,
	}
	path, err := a.store.JumpPath(h.ID)
	a.setPoolKey(&cfg, h, path)
	if err != nil && !errors.Is(err, assets.ErrNotFound) {
		cfg.Dial = func(context.Context, string, string) (net.Conn, error) { return nil, err }
		return cfg
	}
	for _, j := range path {
		cfg.Jumps = append(cfg.Jumps, session.Hop{
			Name: j.Label(), ID: j.ID, Addr: j.Addr(), User: j.User, HostKey: a.known.Callback(),
			Timeout:     time.Duration(j.ConnectTimeout) * time.Second,
			Credentials: func(context.Context) (session.Credentials, error) { return a.credentials(c, j) },
		})
	}
	// The proxy is the host's; with none, the first jump host's own, as
	// that is how that host is reached.
	proxyID := h.ProxyID
	if proxyID == "" && len(path) > 0 {
		proxyID = path[0].ProxyID
	}
	if px, ok := a.store.Proxy(proxyID); ok {
		cfg.Proxy = a.proxyDialer(px)
	}
	return cfg
}

// proxyDialer dials through px, its password read from the keychain
// when it is needed.
func (a *App) proxyDialer(px assets.Proxy) *netproxy.Dialer {
	kind := netproxy.SOCKS5
	if px.Kind == assets.ProxyHTTP {
		kind = netproxy.HTTP
	}
	return &netproxy.Dialer{
		Kind: kind, Addr: px.Addr(), User: px.User, Forward: a.p.Dial,
		Password: func(context.Context) (string, error) {
			b, err := a.kc.Get(keychain.ProxyPassword(px.ID))
			if errors.Is(err, keychain.ErrNotFound) {
				return "", nil
			}
			return string(b), err
		},
	}
}

// poolKey is the identity of a host's shared connection: the host and
// every jump host before it, each with who and where it logs in as, how,
// and through which proxy, so that editing any of them connects anew.
func (a *App) poolKey(h assets.Host) string {
	var cfg session.Config
	path, _ := a.store.JumpPath(h.ID)
	a.setPoolKey(&cfg, h, path)
	return cfg.Key
}

func (a *App) setPoolKey(cfg *session.Config, h assets.Host, path []assets.Host) {
	key := a.hopKey(h)
	agent := usesAgent(h)
	if len(h.JumpChain) > 0 && len(path) == 0 {
		// Not saved, or a bad chain: the IDs, as the dial will fail.
		key += "|" + strings.Join(h.JumpChain, ",")
	}
	for _, j := range path {
		key += "|" + a.hopKey(j)
		agent = agent || usesAgent(j)
	}
	cfg.Key = key
	if session.AgentSocketSupported && agent {
		cfg.RefreshAgent = func() (string, string) { return a.agentConnection(key) }
		cfg.Key, cfg.AgentSocket = cfg.RefreshAgent()
	}
}

// hopKey is one hop of poolKey.
func (a *App) hopKey(h assets.Host) string {
	key := h.ID + "|" + h.User + "@" + h.Addr() + "|" + string(h.Auth) + "|" + h.CredentialID
	if cr, ok := a.store.Credential(h.CredentialID); ok && h.Auth == assets.AuthCredential {
		key += ":" + cr.User + ":" + string(cr.Kind)
	}
	if h.Auth == assets.AuthPassword || h.Auth == assets.AuthKey {
		key += "|" + h.Updated.String()
		a.mu.Lock()
		for _, kind := range keychain.Kinds {
			key += ":" + strconv.Itoa(a.typedGen[keychain.Host(h.ID, kind)])
		}
		a.mu.Unlock()
	}
	key += "|" + h.ProxyID
	if p, ok := a.store.Proxy(h.ProxyID); ok {
		key += ":" + string(p.Kind) + ":" + p.User + "@" + net.JoinHostPort(p.Address, strconv.Itoa(p.Port))
	}
	return key
}

// promptKey is where the secret the user types for h goes in a.typed,
// and whether it is a passphrase; "" when nothing typed would help (an
// agent, a key that was refused or is missing).
func (a *App) promptKey(h assets.Host, kind session.Kind) (key string, passphrase bool) {
	switch h.Auth {
	case assets.AuthPassword:
		return keychain.Host(h.ID, keychain.Password), false
	case assets.AuthKey:
		if kind == session.KindPassphrase {
			return keychain.Host(h.ID, keychain.Passphrase), true
		}
	case assets.AuthAsk:
		return "ask/" + h.ID, false
	case assets.AuthCredential:
		cr, ok := a.store.Credential(h.CredentialID)
		if !ok {
			return "", false
		}
		if cr.Kind == assets.CredPassword {
			return keychain.Cred(cr.ID, keychain.Password), false
		}
		if kind == session.KindPassphrase {
			return keychain.Cred(cr.ID, keychain.Passphrase), true
		}
	}
	return "", false
}

// credentials, h's for the connection c (c's host or one of its jump
// hosts), are read off the UI thread: what the user typed this run, then
// the keychain. An agent's keys are never read.
func (a *App) credentials(c *conn, h assets.Host) (session.Credentials, error) {
	typed := func(key string) string {
		a.mu.Lock()
		defer a.mu.Unlock()
		if c.tried == nil {
			c.tried = map[string]int{}
		}
		c.tried[key] = a.typedGen[key]
		return a.typed[key]
	}
	var out session.Credentials
	switch h.Auth {
	case assets.AuthPassword, assets.AuthKey:
		if h.Auth == assets.AuthKey && isTemp(h.ID) {
			return a.quickIdentityCredentials(h.ID, typed)
		}
		return a.hostCredentials(h, typed)
	case assets.AuthAgent:
		out.Agent = true
	case assets.AuthNone:

		out.None = true
	case assets.AuthCredential:
		cr, ok := a.store.Credential(h.CredentialID)
		if !ok {
			return out, session.ErrNoCredentials
		}
		out.User = cr.User
		switch cr.Kind {
		case assets.CredPassword:
			key := keychain.Cred(cr.ID, keychain.Password)
			out.Password = typed(key)
			if out.Password == "" {
				b, err := a.kc.Get(key)
				if err != nil {
					if errors.Is(err, keychain.ErrNotFound) {
						return out, session.ErrNoCredentials
					}
					return out, err
				}
				out.Password = string(b)
			}
		case assets.CredKey:
			key, err := a.kc.Get(keychain.Cred(cr.ID, keychain.PrivateKey))
			if err != nil {
				if errors.Is(err, keychain.ErrNotFound) {
					return out, session.ErrNoCredentials
				}
				return out, err
			}
			out.PrivateKey, out.Certificate = key, []byte(cr.Certificate)
			pk := keychain.Cred(cr.ID, keychain.Passphrase)
			if p := typed(pk); p != "" {
				out.Passphrase = []byte(p)
			} else if !cr.AskPassphrase {
				var err error
				out.Passphrase, err = a.kc.Get(pk)
				if err != nil && !errors.Is(err, keychain.ErrNotFound) {
					return out, err
				}
			}
		}
	default:
		// The password typed for it, else the keys of this computer, and
		// the password is asked when none of them logs in.
		out.PasswordPrompt = true
		out.Password = typed("ask/" + h.ID)
		if out.Password == "" {
			if !a.lkOn.Load() {
				return out, session.ErrNoCredentials
			}
			a.localKeyCredentials(&out, h, typed)
		}
	}
	return out, nil
}

// localKeyPrompt is where the passphrase typed for the key of this
// computer of KeyID id goes in a.typed.
func localKeyPrompt(id string) string { return "localkey/" + id }

// localKeyCredentials offers h the agent's keys and the key files of this
// computer for it, those that logged in to h last first. An encrypted
// key opens with the passphrase typed this run, else the one remembered;
// typed is nil where nothing is typed (MCP).
func (a *App) localKeyCredentials(out *session.Credentials, h assets.Host, typed func(string) string) {
	f := localkeys.Find(a.homeDir(), a.localUser(), h.Name, h.Address)
	out.TryAgent, out.IdentitiesOnly, out.Prefer = true, f.IdentitiesOnly, a.lk.Last(h.ID)
	a.mu.Lock()
	for id := range a.skipKeys {
		out.Skip = append(out.Skip, id)
	}
	a.mu.Unlock()
	for i := range f.Keys {
		k := &f.Keys[i]
		if !k.Encrypted {
			continue
		}
		id := session.KeyID(k.Public)
		if typed != nil {
			if p := typed(localKeyPrompt(id)); p != "" {
				k.Passphrase = []byte(p)
				continue
			}
		}
		if a.lk.IsRemembered(id) {
			if b, err := a.kc.Get(keychain.LocalKeyPassphrase(id)); err == nil {
				k.Passphrase = b
			}
		}
	}
	out.LocalKeys = f.Keys
	out.OnKey = func(id string) {
		if !isTemp(h.ID) {
			a.lk.SetLast(h.ID, id)
		}
		a.rememberOnLogin(id)
	}
}
