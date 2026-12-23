package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/ai/llm"
	"panessh/internal/data/settings"
	"panessh/internal/platform/applog"
	"panessh/internal/secret/keychain"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// providerForm edits one built-in provider. The API key is never written
// into settings; an empty key on edit keeps the keychain entry. An
// advanced parameter is sent only while its box is ticked.
type providerForm struct {
	id                 string
	name, base, model  string
	key, headers       string
	format             int
	models             []string
	useTemp, useTopP   bool
	useTokens, legacy  bool
	temp, topP, tokens float64
	advanced           bool
	isNew              bool
	err, warn, test    string
	testing, fetching  bool
	// fetched is how many models the last fetch found, -1 before one;
	// fetchErr is why it failed.
	fetched  int
	fetchErr string
	hold     kit.FocusHold
	// showKey shows the key typed; find filters the models, add is the one
	// being typed.
	showKey   bool
	find, add string
	// proxy is the proxy choice (settings.AIProvider.Proxy)
	proxy string
	meta  providerMetadata
}

// providerFormats are the wire formats in the order the sheet lists them.
var providerFormats = []string{settings.AIFormatChat, settings.AIFormatResponses, settings.AIFormatAnthropic, settings.AIFormatTypeSafe}

// jevModels are TypeSafe's decision models, which its API does not list.
var jevModels = []string{settings.AIJevModel, "jev-preview"}

func formatIndex(format string) int {
	for i, f := range providerFormats {
		if f == format {
			return i
		}
	}
	return 0
}

// provider is the profile the form describes, before it is checked.
func (f *providerForm) provider(id string) settings.AIProvider {
	p := settings.AIProvider{ID: id, Name: strings.TrimSpace(f.name), Format: providerFormats[f.format],
		BaseURL: strings.TrimSpace(f.base), Model: strings.TrimSpace(f.model), Models: f.models,
		LegacyMaxTokens: f.legacy && f.format == 0, Proxy: f.proxy}
	if f.useTemp {
		v := f.temp
		p.Temperature = &v
	}
	if f.useTopP {
		v := f.topP
		p.TopP = &v
	}
	if f.useTokens {
		v := int(f.tokens)
		p.MaxTokens = &v
	}
	return p
}

// llmClient is the client for one profile and its key, going out
// through the profile's proxy.
func (a *App) llmClient(p settings.AIProvider, key string) *llm.Client {
	hdr := map[string]string{}
	for k, v := range p.Headers {
		hdr[k] = v
	}
	endpoint := applog.SafeEndpoint(p.BaseURL)
	cl := &llm.Client{Format: p.Format, BaseURL: p.BaseURL, APIKey: key, Model: p.Model, Headers: hdr,
		Temperature: p.Temperature, TopP: p.TopP, LegacyMaxTokens: p.LegacyMaxTokens, HTTP: a.proxyClient(p.Proxy),
		Timeout: time.Duration(a.settings.AIRequestTimeout) * time.Second,
		OnWarning: func(code string, diag llm.ProtocolDiag) {
			fields := map[string]any{"code": code, "diag": diag}
			if p.ID != "" {
				fields["provider_id"] = p.ID
			}
			if endpoint != "" {
				fields["endpoint"] = endpoint
			}
			a.logEvent("warn", "ai.llm", "protocol compatibility fallback", fields)
		}}
	if p.MaxTokens != nil {
		cl.MaxTokens = *p.MaxTokens
	} else if p.CanChat() {
		for id, d := range p.ModelDefaults {
			if n := d.RequestLimit(); n > 0 {
				if cl.ModelMaxTokens == nil {
					cl.ModelMaxTokens = make(map[string]int)
				}
				cl.ModelMaxTokens[id] = n
			}
		}
	}
	return cl
}

// forgetConsent drops one host's first-use confirmation and saves it.
// A save error leaves the in-memory list unchanged and shows a toast.
func (a *App) forgetConsent(hostID string) {
	old := a.settings
	s := a.settings
	next := make([]string, 0, len(s.AIConsentHosts))
	for _, id := range s.AIConsentHosts {
		if id != hostID {
			next = append(next, id)
		}
	}
	s.AIConsentHosts = next
	if err := a.ApplySettings(s); err != nil {
		a.settings = old
		a.toast(func(m locales.Messages) ui.Toast {
			return ui.Toast{Title: m.ErrGeneric(err.Error()), Type: "error"}
		})
	}
}

func (a *App) openProvider(p *settings.AIProvider) {
	f := &providerForm{base: providerURLHint(0), isNew: p == nil, temp: 1, topP: 1, tokens: 8192, fetched: -1}
	if p != nil {
		f.id, f.name, f.base, f.model = p.ID, p.Name, p.BaseURL, p.Model
		f.format, f.models, f.legacy = formatIndex(p.Format), append([]string(nil), p.Models...), p.LegacyMaxTokens
		f.proxy = p.Proxy
		f.editModelDefaults(p.ModelDefaults)
		if p.Temperature != nil {
			f.useTemp, f.temp = true, *p.Temperature
		}
		if p.TopP != nil {
			f.useTopP, f.topP = true, *p.TopP
		}
		if p.MaxTokens != nil {
			f.useTokens, f.tokens = true, float64(*p.MaxTokens)
		}
		var b strings.Builder
		for k, v := range p.Headers {
			fmt.Fprintf(&b, "%s: %s\n", k, v)
		}
		f.headers = b.String()
		f.advanced = f.useTemp || f.useTopP || f.useTokens || f.headers != ""
	}
	a.prov, a.provOpen = f, true
}

// providerURLHint is the official default base URL for a wire format.
func providerURLHint(format int) string {
	switch providerFormats[format] {
	case settings.AIFormatAnthropic:
		return "https://api.anthropic.com/v1"
	case settings.AIFormatTypeSafe:
		return "https://api.typesafe.ai/v1"
	}
	return "https://api.openai.com/v1"
}

func (a *App) providerDelete(c *ui.Context, m locales.Messages) {
	if !a.provDeleting {
		return
	}
	name := a.provDeleteID
	if p := a.providerByID(a.provDeleteID); p != nil && p.Name != "" {
		name = p.Name
	}
	switch ui.AlertDialog(c, &a.provDeleting, m.Delete(), m.AiDeleteProviderConfirm(name), m.Cancel(), m.Delete()) {
	case 1:
		id := a.provDeleteID
		a.runSecretAction(func() error { return a.deleteProvider(id) }, func(err error) { a.toastError(m.ErrGeneric(secretStoreErrorText(m, err))) })
	}
}

func (a *App) saveProvider(m locales.Messages) bool {
	if a.prov != nil && strings.TrimSpace(a.prov.key) != "" && !a.unlocked() {
		draft := a.prov
		a.withSecrets(func() {
			if a.prov == draft {
				a.saveProvider(m)
			}
		})
		return false
	}

	f := a.prov
	if f == nil {
		return false
	}
	f.err, f.warn = "", ""
	f.addModel()
	name, base, model := strings.TrimSpace(f.name), strings.TrimSpace(f.base), strings.TrimSpace(f.model)
	switch {
	case name == "":
		f.err = m.RequiredField(m.FieldName())
		return false
	case base == "":
		f.err = m.RequiredField(m.AiProviderURL())
		return false
	case model == "":
		f.err = m.RequiredField(m.AiDefaultModel())
		return false
	}
	warn, err := settings.CheckBaseURL(base)
	if err != nil {
		f.err = m.AiBadURL()
		return false
	}
	if warn != nil {
		f.warn = m.AiHTTPWarn()
	}
	hdr, err := parseHeaders(f.headers)
	if err != nil {
		f.err = m.AiBadHeader()
		return false
	}
	if f.discardsModels() && !f.discardConfirmed() {
		f.err = m.AiMetaDiscard()
		return false
	}
	defaults, invalid := f.modelDefaults()
	if invalid != "" {
		f.err = m.AiMetaInvalid(invalid)
		return false
	}
	id := f.id
	if id == "" {
		id = newProviderID()
	}
	var previousKey []byte
	keyChanged := false
	if key := strings.TrimSpace(f.key); key != "" {
		previousKey, err = a.kc.Get(keychain.AIKey(id))
		if err != nil && !errors.Is(err, keychain.ErrNotFound) {
			f.err = m.ErrGeneric(secretStoreErrorText(m, err))
			return false
		}
		if err := a.kc.Set(keychain.AIKey(id), []byte(key)); err != nil {
			f.err = m.ErrGeneric(secretStoreErrorText(m, err))
			return false
		}
		keyChanged = true
		a.invalidateAIProvider(id)
	} else if f.isNew {
		f.err = m.AiNoKey()
		return false
	}
	p := f.provider(id)
	p.ModelDefaults = defaults
	p.Headers = hdr
	s := a.settings
	next := append([]settings.AIProvider{}, s.AIProviders...)
	found := false
	for i := range next {
		if next[i].ID == id {
			next[i] = p
			found = true
		}
	}
	if !found {
		next = append(next, p)
	}
	s.AIProviders = next
	if err := a.ApplySettings(s); err != nil {
		f.err = m.AiSettingsSaveFailed()
		if keyChanged {
			var rollback error
			if previousKey == nil {
				rollback = a.kc.Delete(keychain.AIKey(id))
			} else {
				rollback = a.kc.Set(keychain.AIKey(id), previousKey)
			}
			if rollback != nil {
				f.err = m.AiSettingsRollbackFailed()
			}
		}
		return false
	}
	f.key = ""
	f.id = id
	// A plain-HTTP warning stays on the open sheet; the profile is saved.
	if warn == nil {
		a.provOpen = false
	}
	return true
}

func (a *App) deleteProvider(id string) error {
	// Revoke cached clients even if metadata persistence subsequently fails
	a.invalidateAIProvider(id)
	if err := a.kc.Delete(keychain.AIKey(id)); err != nil && !errors.Is(err, keychain.ErrNotFound) {
		return err
	}
	s := a.settings
	next := make([]settings.AIProvider, 0, len(s.AIProviders))
	for _, p := range s.AIProviders {
		if p.ID != id {
			next = append(next, p)
		}
	}
	s.AIProviders = next
	if s.AIReviewProvider == id {
		s.AIReviewProvider = ""
	}
	if s.AIDefaultProvider == id {
		s.AIDefaultProvider = ""
	}
	return a.ApplySettings(s)
}

// formKey is the key the form's requests use: the one typed, else the saved one.
func (a *App) formKey(f *providerForm) (string, error) {
	if key := strings.TrimSpace(f.key); key != "" {
		return key, nil
	}
	if f.id == "" {
		return "", nil
	}
	b, err := a.kc.Get(keychain.AIKey(f.id))
	if errors.Is(err, keychain.ErrNotFound) {
		return "", nil
	}
	return strings.TrimSpace(string(b)), err
}

func (a *App) testProvider() {
	if a.prov != nil && a.prov.id != "" && strings.TrimSpace(a.prov.key) == "" && !a.unlocked() {
		draft := a.prov
		a.withSecrets(func() {
			if a.prov == draft {
				a.testProvider()
			}
		})
		return
	}

	f := a.prov
	if f == nil || f.testing {
		return
	}
	key, err := a.formKey(f)
	if err != nil {
		f.err = secretStoreErrorText(locales.In(a.settings.Language), err)
		return
	}
	if key == "" {
		f.test = "key"
		return
	}
	hdr, _ := parseHeaders(f.headers)
	p := f.provider(f.id)
	p.Headers = hdr
	cl := a.llmClient(p, key)
	f.testing = true
	f.test = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := cl.Test(ctx)
		if err != nil {
			a.logAIFailure("probe", &p, p.Model, err)
		}
		a.post(func() {
			if a.prov != f {
				return
			}
			f.testing = false
			if err != nil {
				f.test = strings.ReplaceAll(err.Error(), key, "[redacted]")
				return
			}
			f.test = "ok"
		})
	}()
}

// fetchModels lists the endpoint's chat models for the model field and
// the panes' model menu; they are kept when the profile is saved.
func (a *App) fetchModels() {
	if a.prov != nil && a.prov.id != "" && strings.TrimSpace(a.prov.key) == "" && !a.unlocked() {
		draft := a.prov
		a.withSecrets(func() {
			if a.prov == draft {
				a.fetchModels()
			}
		})
		return
	}

	f := a.prov
	if f == nil || f.fetching {
		return
	}
	key, err := a.formKey(f)
	if err != nil {
		f.err = secretStoreErrorText(locales.In(a.settings.Language), err)
		return
	}
	if key == "" {
		f.fetchErr = "key"
		return
	}
	hdr, _ := parseHeaders(f.headers)
	p := f.provider(f.id)
	p.Headers = hdr
	cl := a.llmClient(p, key)
	choice := f.modelKey()
	f.fetching, f.fetchErr = true, ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		ids, err := cl.ListModels(ctx)
		if err != nil {
			a.logAIFailure("list_models", &p, "", err)
		}
		a.post(func() {
			if a.prov != f {
				return
			}
			f.fetching = false
			current := f.modelKey()
			if current.base != choice.base || current.format != choice.format {
				return
			}
			if err != nil {
				f.fetchErr = strings.ReplaceAll(err.Error(), key, "[redacted]")
				return
			}
			f.models, f.fetched = ids, len(ids)
			if current.id == "" && choice.id == "" && len(ids) > 0 {
				f.model = ids[0]
			}
		})
	}()
}

func parseHeaders(s string) (map[string]string, error) {
	h := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			return nil, settings.ErrHeader
		}
		h[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	if len(h) == 0 {
		return nil, nil
	}
	if err := settings.CheckHeaders(h); err != nil {
		return nil, err
	}
	return h, nil
}

func newProviderID() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "p" + strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return "p" + hex.EncodeToString(b[:])
}

func linesOf(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.ContainsRune(line, 0) {
			out = append(out, line)
		}
	}
	return out
}

func hostModeIndex(mode string) int {
	switch mode {
	case "ask":
		return 1
	case "review":
		return 2
	case "full":
		return 3
	default:
		return 0
	}
}

// aiHostFields is the host editor's AI section.
func (a *App) aiHostFields(c *ui.Context, m locales.Messages, tok theme.Tokens, f *hostForm) {
	ui.Collapsible(c.Key("f:ai"), m.AiSettings(), &f.aiOpen, func() {
		ui.Column(c).Gap(8).FillWidth().Margin(8, 0, 0, 0).Children(func() {
			ui.Text(c, m.AiHostMode()).FontSize(theme.Footnote).TextColor(tok.TextMuted)
			if kit.Segmented(c.Key("f:aimode"), &f.aiIdx, false, m.AiModeInherit(), m.AiModeAsk(), m.AiModeReview(), m.AiModeFull()).Label(m.AiHostMode()).Changed() {
				if f.aiIdx == 3 && f.orig.AIPolicy.Mode != "full" && !f.fullOK {
					f.aiIdx = f.aiPrev
					a.openFull("host", 0)
				} else {
					f.aiPrev = f.aiIdx
				}
			}
			ui.Text(c, m.AiWritableRoots()).FontSize(theme.Footnote).TextColor(tok.TextMuted)
			ui.Text(c, m.AiWritableRootsNote()).FontSize(theme.Caption).TextColor(tok.TextMuted)
			kit.TextArea(c.Key("f:roots"), &f.roots).FillWidth().Height(64)
			ui.Text(c, m.AiSensitive()).FontSize(theme.Footnote).TextColor(tok.TextMuted)
			ui.Text(c, m.AiSensitiveNote()).FontSize(theme.Caption).TextColor(tok.TextMuted)
			kit.TextArea(c.Key("f:sens"), &f.sens).FillWidth().Height(64)
		})
	})
}

// maxToolCallsValue reads the tool-call limit field: empty is the default
// (nil), 0 is no limit, and any other value must be a whole number the
// setting accepts. A text that is none of these leaves the setting as it was.
// No limit takes the explicit 0 so that clearing the field never lifts it.
func maxToolCallsValue(text string) (*int, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, true
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 0 || n > settings.AIMaxToolCallsMax {
		return nil, false
	}
	return &n, true
}

// maxToolCallsCommit parses the field on Enter or blur: empty is the default
// (nil), 0 is no limit, whole numbers above AIMaxToolCallsMax clamp to the cap,
// and negative or non-integer text is rejected so the field restores its value.
func maxToolCallsCommit(text string) (*int, bool) {
	if v, ok := maxToolCallsValue(text); ok {
		return v, true
	}
	trimmed := strings.TrimSpace(text)
	n, err := strconv.Atoi(trimmed)
	if (err == nil && n > settings.AIMaxToolCallsMax) || (errors.Is(err, strconv.ErrRange) && allDigits(strings.TrimPrefix(trimmed, "+"))) {
		cap := settings.AIMaxToolCallsMax
		return &cap, true
	}
	return nil, false
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func sameIntPtr(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// maxToolCallsText is the setting as the field shows it, empty when unset
// so that the placeholder shows the default.
func maxToolCallsText(n *int) string {
	if n == nil {
		return ""
	}
	return strconv.Itoa(*n)
}
