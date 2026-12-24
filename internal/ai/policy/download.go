package policy

import "strings"

// gradeDownload grades curl and wget. A plain GET to stdout is Medium
// "network". A saved file makes the category a write, at least Medium: a
// destination under /tmp is not a low-risk write, and a disk or auth-path
// destination raises it further. A request that sends something, a body, a
// form or a file, is High: it is how data leaves the host.
//
// A grant is for the one host the URLs name (Grade.Host). An option this
// does not know, or one that sends the request elsewhere or reads more of it
// from a file, leaves the command Once: asked for every time.
func (e *shellEnv) gradeDownload(name string, args []arg) partial {
	g := partial{cat: "network", risk: RiskMedium, prefix: name, why: "download", curl: true}
	opts := curlOpts
	if name == "wget" {
		opts = wgetOpts
	}
	var dests []string
	remoteName, sends, urls := false, false, 0
	apply := func(o netOpt, val string) {
		switch o.kind {
		case optSafe:
		case optFile:
			dests = append(dests, val)
		case optDir:
			dests = append(dests, strings.TrimRight(val, "/")+"/f")
		case optRemoteName:
			remoteName = true
		case optSend:
			sends = true
		case optMethod:
			if m := strings.ToUpper(val); m != "GET" && m != "HEAD" {
				sends = true
			}
		case optHeader:
			// curl reads the headers of -H @file from it.
			if strings.HasPrefix(val, "@") {
				sends = true
			}
		default:
			g.once = true
		}
	}
	url := func(raw string) {
		urls++
		host, ok := urlHost(raw)
		if !ok {
			g.once = true
			return
		}
		g = g.with(g, partial{host: host})
	}
	for i := 1; i < len(args); i++ {
		if !args[i].ok {
			g.once = true
			continue
		}
		t := args[i].text
		if t == "-" || !strings.HasPrefix(t, "-") {
			url(t)
			continue
		}
		// value is the operand of an option: what is attached to it, else
		// the next word.
		value := func(attached string, has bool) string {
			if has {
				return attached
			}
			i++
			if i < len(args) && args[i].ok {
				return args[i].text
			}
			g.once = true
			return ""
		}
		if strings.HasPrefix(t, "--") {
			word, attached, has := strings.Cut(t[2:], "=")
			if word == "" {
				continue // the end of the options
			}
			o := opts.long(word)
			val := ""
			if o.takes {
				val = value(attached, has)
			}
			if o.kind == optURL {
				url(val)
				continue
			}
			apply(o, val)
			continue
		}
		if o, ok := opts.words[t[1:]]; ok { // wget's -nc and the like
			apply(o, "")
			continue
		}
		for j := 1; j < len(t); j++ {
			o := opts.short[t[j]]
			if !o.takes {
				apply(o, "")
				continue
			}
			apply(o, value(t[j+1:], j+1 < len(t)))
			break
		}
	}
	if urls == 0 {
		g.once = true
	}
	if remoteName {
		if dir := firstNonEmpty(e.dir, e.scope.Home); dir != "" {
			dests = append(dests, strings.TrimRight(dir, "/")+"/f")
		} else {
			g.once = true // saved somewhere not known
		}
	}
	for _, dest := range dests {
		if dest != "" && dest != "-" {
			g = mergeDownload(g, e.gradeWrite(dest, writeRedirect))
		}
	}
	if sends {
		g = better(partial{cat: "network", risk: RiskHigh, prefix: name, why: "upload", curl: true}, g)
	}
	return g
}

// urlHost is the host an http or https URL names, with its port, as curl
// reads it: the scheme may be left out. ok is false for another scheme, and
// for one curl would expand into several.
func urlHost(raw string) (host string, ok bool) {
	scheme, rest, has := strings.Cut(raw, "://")
	if !has {
		rest = raw
	} else if s := strings.ToLower(scheme); s != "http" && s != "https" {
		return "", false
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	// curl keeps a backslash in the authority, so in pypi.org\@other the
	// host is other. Browsers end the host at the backslash. Name no host
	// when the two can disagree.
	if strings.ContainsAny(rest, "\\\t\r\n") {
		return "", false
	}
	if i := strings.LastIndexByte(rest, '@'); i >= 0 {
		rest = rest[i+1:]
	}
	if rest == "" || strings.ContainsAny(rest, "{}[]$%* ") {
		return "", false
	}
	return strings.ToLower(rest), true
}

// netOpt is an option of curl or wget: whether it takes an operand, and what
// it means for the grade. The zero one is an option gradeDownload does not
// vouch for.
type netOpt struct {
	takes bool
	kind  optKind
}

type optKind int

const (
	optUnsure     optKind = iota
	optSafe               // how it downloads or what it prints
	optFile               // the file it saves to
	optDir                // the folder it saves in
	optRemoteName         // saves in the working folder
	optSend               // sends a body, a form or a file
	optMethod             // the method of the request
	optHeader             // a header, or @ and a file of them
	optURL                // the URL
)

// netOpts are the options of one of the two: short by letter, words those
// short ones of two letters, and longs by name.
type netOpts struct {
	short [256]netOpt
	words map[string]netOpt
	longs map[string]netOpt
}

// long is the option --name. One cut short, as curl and wget take when it is
// the only one it can be, is not vouched for; it takes an operand when one
// that begins with it does, so that this is not taken for a URL.
func (o *netOpts) long(name string) netOpt {
	if opt, ok := o.longs[name]; ok {
		return opt
	}
	for full, opt := range o.longs {
		if strings.HasPrefix(full, name) {
			if opt.kind == optSend {
				return opt
			}
			return netOpt{takes: opt.takes}
		}
	}
	return netOpt{}
}

func (o *netOpts) add(kind optKind, takes bool, letters string, names ...string) {
	for i := 0; i < len(letters); i++ {
		o.short[letters[i]] = netOpt{takes, kind}
	}
	for _, n := range names {
		o.longs[n] = netOpt{takes, kind}
	}
}

var curlOpts = func() *netOpts {
	o := &netOpts{longs: map[string]netOpt{}}
	o.add(optSafe, false, "#46fgiIJLNRsSvVZ", "silent", "show-error", "fail", "fail-with-body", "fail-early", "location", "include", "head",
		"verbose", "compressed", "remote-header-name", "progress-bar", "no-progress-meter", "ipv4", "ipv6", "globoff", "no-buffer", "http1.1",
		"http2", "http3", "tlsv1.2", "tlsv1.3", "create-dirs", "remote-time", "parallel", "retry-connrefused", "retry-all-errors", "version")
	o.add(optSafe, true, "ACmryYz", "user-agent", "continue-at", "max-time", "range", "connect-timeout", "retry", "retry-delay", "retry-max-time",
		"limit-rate", "max-filesize", "max-redirs", "speed-limit", "speed-time", "time-cond")
	o.add(optFile, true, "oDc", "output", "dump-header", "cookie-jar", "trace", "trace-ascii", "stderr", "etag-save")
	o.add(optDir, true, "", "output-dir")
	o.add(optRemoteName, false, "O", "remote-name", "remote-name-all")
	o.add(optSend, true, "dFT", "data", "data-ascii", "data-binary", "data-raw", "data-urlencode", "form", "form-string", "json", "upload-file",
		"url-query", "mail-from", "mail-rcpt", "quote")
	o.add(optMethod, true, "X", "request")
	o.add(optHeader, true, "H", "header", "proxy-header")
	o.add(optURL, true, "", "url")
	o.add(optUnsure, true, "behEKPQtuUwx", "cookie", "referer", "help", "cert", "config", "ftp-port", "telnet-option", "user", "proxy-user",
		"write-out", "proxy", "preproxy", "resolve", "connect-to", "netrc-file", "key", "cacert", "capath", "interface", "unix-socket",
		"abstract-unix-socket", "doh-url", "dns-servers", "socks4", "socks4a", "socks5", "socks5-hostname", "proto", "proto-default",
		"proto-redir", "noproxy", "oauth2-bearer", "aws-sigv4", "request-target", "etag-compare", "ciphers", "pinnedpubkey")
	return o
}()

var wgetOpts = func() *netOpts {
	o := &netOpts{longs: map[string]netOpt{}, words: map[string]netOpt{}}
	o.add(optSafe, false, "qvcNS46xV", "quiet", "verbose", "no-verbose", "continue", "timestamping", "server-response", "no-clobber", "spider",
		"show-progress", "https-only", "inet4-only", "inet6-only", "content-disposition", "no-directories", "force-directories",
		"no-host-directories", "no-cache", "no-dns-cache", "version")
	o.add(optSafe, true, "tTwQUB", "tries", "timeout", "dns-timeout", "connect-timeout", "read-timeout", "wait", "waitretry", "quota",
		"user-agent", "progress", "max-redirect", "limit-rate", "compression", "report-speed")
	o.add(optFile, true, "Ooa", "output-document", "output-file", "append-output", "save-cookies")
	o.add(optDir, true, "P", "directory-prefix")
	o.add(optSend, true, "", "post-data", "post-file", "body-data", "body-file")
	o.add(optMethod, true, "", "method")
	o.add(optHeader, true, "", "header")
	o.add(optUnsure, true, "ADeiIlRX", "accept", "reject", "domains", "exclude-domains", "execute", "input-file", "level", "base", "config",
		"user", "password", "http-user", "http-password", "proxy-user", "proxy-password", "load-cookies", "referer", "certificate",
		"private-key", "ca-certificate", "ca-directory", "bind-address", "include-directories", "exclude-directories", "cut-dirs",
		"use-askpass", "warc-file")
	for _, w := range []string{"nc", "nv", "nd", "nH"} {
		o.words[w] = netOpt{kind: optSafe}
	}
	return o
}()
