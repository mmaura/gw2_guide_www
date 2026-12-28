package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

const firstMail = "first@exemple.test"

// TestPasswordProof uses values computed by the code of the site, which checks
// the same file (tests/chiffrement.test.mjs).
func TestPasswordProof(t *testing.T) {
	content, err := os.ReadFile("testdata/password-proof.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors []struct{ Email, Password, Proof string }
	if err := json.Unmarshal(content, &vectors); err != nil || len(vectors) != 2 {
		t.Fatal(err, len(vectors))
	}
	for _, v := range vectors {
		if p, err := passwordProof(v.Email, v.Password); err != nil || base64url.EncodeToString(p) != v.Proof {
			t.Errorf("%s : %v", v.Email, err)
		}
	}
}

func mountInitial(t *testing.T) *bancComptes {
	return monterComptes(t, func(c *Config) { c.Origins = []string{"http://localhost:4321"} })
}

// initialSubtoken is what local.sh asks for: no challenge in its addresses.
func (b *bancComptes) initialSubtoken(id, name string, change func(map[string]any), guilds ...string) string {
	return b.sousCle("", time.Now().Add(5*time.Minute), id, name, guildList(guilds), func(m map[string]any) {
		m["urls"] = initialAccountURLs
		if change != nil {
			change(m)
		}
	})
}

// start plays one start of the server: the password written to the log, if any,
// and the whole log of this start.
func (b *bancComptes) start(email, subtoken string) (password, log string) {
	b.Helper()
	api := b.interne()
	api.config.InitialAccount = &InitialAccount{email, subtoken}
	b.journal.Reset()
	api.ensureInitialAccount(b.Context())
	log = b.journal.String()
	if strings.Contains(log, "@") || subtoken != "" && strings.Contains(log, subtoken) {
		b.Errorf("address or sub-key in the log : %s", log)
	}
	if m := regexp.MustCompile(` password=(\S+)`).FindStringSubmatch(log); m != nil {
		password = m[1]
		if !regexp.MustCompile(`^[a-z2-7]{26}$`).MatchString(password) {
			b.Errorf("password format : %q", password)
		}
	}
	return
}

func (b *bancComptes) proof(email, password string) string {
	b.Helper()
	p, err := passwordProof(email, password)
	if err != nil {
		b.Fatal(err)
	}
	return base64url.EncodeToString(p)
}

func (b *bancComptes) login(email, password string) (int, string) {
	b.Helper()
	code, v := b.poster("/api/sessions", "", map[string]string{"email": email, "password_proof": b.proof(email, password)})
	token, _ := v["token"].(string)
	return code, token
}

const accountState = "SELECT concat_ws(' ', email, password_hash, vault, initial_password) FROM accounts WHERE gw2_id = $1"

func TestInitialAccount(t *testing.T) {
	b := mountInitial(t)
	first, _ := b.start(" First@Exemple.test ", b.initialSubtoken("id-1", "First.1234", nil, "other", strings.ToLower(guilde)))
	if first == "" {
		t.Fatal("no password in the log")
	}
	b.attendu("guilds kept", b.scan("SELECT string_agg(guild_id, ' ' ORDER BY guild_id) FROM account_guilds g JOIN accounts c ON c.id = g.account_id WHERE gw2_id = 'ID-1'"), guilde+" OTHER")
	b.attendu("clear password in the base", strings.Contains(b.scan("SELECT string_agg(c::text, ' ') FROM accounts c"), first), false)
	code, site := b.login(firstMail, first)
	b.attendu("login", code, 201)
	b.attendu("upload allowed", b.demander("POST", "/api/logs", site, nil), "422 invalid_log")
	b.attendu("vault", b.demander("PUT", "/api/vault", site, map[string]string{"vault": coffreA}), 200)
	device := b.createPairingCode(site, "PC")

	// Restart: the sub-key has expired and the API is not even needed.
	b.gw2.panne = 503
	second, _ := b.start(firstMail, "old.sub.key")
	if second == "" || second == first {
		t.Fatal("no new password after a restart")
	}
	b.attendu("old session", b.demander("GET", "/api/account", site, nil), "401 invalid_token")
	b.attendu("device kept", b.demander("POST", "/api/logs", device, nil), "422 invalid_log")
	code, _ = b.login(firstMail, first)
	b.attendu("old password", code, 403)
	code, site = b.login(firstMail, second)
	b.attendu("new password", code, 201)
	b.attendu("vault erased", b.demander("GET", "/api/vault", site, nil), "404 vault_empty")

	// The same password sent again is not a chosen one.
	change := func(site, old, chosen string) {
		t.Helper()
		b.attendu("change", b.demander("PUT", "/api/password", site,
			map[string]any{"password_proof": b.proof(firstMail, old), "new_password_proof": b.proof(firstMail, chosen), "vault": nil}), 200)
	}
	change(site, second, second)
	third, _ := b.start(firstMail, "")
	if third == "" {
		t.Fatal("initial password kept as a chosen one")
	}

	_, site = b.login(firstMail, third)
	change(site, third, "chosen password")
	b.attendu("vault", b.demander("PUT", "/api/vault", site, map[string]string{"vault": coffreA}), 200)
	before := b.scan(accountState, "ID-1")
	b.gw2.panne = 0
	for _, email := range []string{firstMail, "another@exemple.test"} { // found by address, then by GW2 account
		password, log := b.start(email, b.initialSubtoken("ID-1", "First.1234", nil, guilde))
		b.attendu("chosen password : "+email, password, "")
		b.attendu("log : "+email, strings.Contains(log, "left unchanged"), true)
	}
	b.attendu("account unchanged", b.scan(accountState, "ID-1"), before)
	b.attendu("session kept", b.demander("GET", "/api/account", site, nil), 200)
	for _, old := range []string{first, second, third} {
		code, _ = b.login(firstMail, old)
		b.attendu("logged password", code, 403)
	}

	// Deleted by its owner: created again only with a fresh proof.
	b.attendu("deletion", b.demander("POST", "/api/account/deletion", site, map[string]string{"password_proof": b.proof(firstMail, "chosen password")}), 200)
	password, _ := b.start(firstMail, "")
	b.attendu("restart after deletion", password, "")
	if password, _ = b.start(firstMail, b.initialSubtoken("ID-1", "First.1234", nil, guilde)); password == "" {
		t.Error("not created again after a deletion")
	}
}

// Every way out of the initial password clears the mark.
func TestInitialPasswordCleared(t *testing.T) {
	b := mountInitial(t)
	flag := func() string { return b.scan("SELECT initial_password::text FROM accounts WHERE gw2_id = 'ID-1'") }
	key := func() string { return b.initialSubtoken("ID-1", "First.1234", nil, guilde) }

	b.start(firstMail, key())
	b.attendu("initial", flag(), "true")
	b.attendu("reset", b.demander("POST", "/api/password-resets", "", map[string]string{"email": firstMail}), 202)
	_, _, link := b.dernier(firstMail)
	b.attendu("reset confirmed", b.demander("POST", "/api/email-links/confirm", "", map[string]string{"token": link, "password_proof": preuveDe("chosen")}), 201)
	b.attendu("after a reset", flag(), "false")
	password, _ := b.start(firstMail, key())
	b.attendu("start after a reset", password, "")

	for _, leave := range []func(){
		func() {
			if err := b.base.detachByName(b.Context(), "First.1234"); err != nil {
				t.Fatal(err)
			}
		},
		func() {
			password, _ := b.start(firstMail, key())
			_, site := b.login(firstMail, password)
			b.attendu("deletion", b.demander("POST", "/api/account/deletion", site, map[string]string{"password_proof": b.proof(firstMail, password)}), 200)
		},
	} {
		leave()
		b.attendu("after leaving", b.scan(accountState, "ID-1"), "f")
	}

	// A mistyped address is corrected as long as the password is initial.
	b.start("typo@exemple.test", key())
	password, _ = b.start(firstMail, key())
	code, _ := b.login(firstMail, password)
	b.attendu("corrected address", code, 201)
	b.attendu("one account", b.scan("SELECT count(*)::text FROM accounts WHERE gw2_id = 'ID-1'"), "1")
}

func TestInitialAccountWithoutGuild(t *testing.T) {
	b := mountInitial(t)
	if password, log := b.start(firstMail, b.initialSubtoken("ID-1", "First.1234", nil)); password == "" {
		t.Error(log)
	}
}

func TestInitialAccountRefused(t *testing.T) {
	b := mountInitial(t)
	good := func() string { return b.initialSubtoken("ID-1", "First.1234", nil, guilde) }
	bad := func(name string, value any) string {
		return b.initialSubtoken("ID-1", "First.1234", func(m map[string]any) { m[name] = value }, guilde)
	}
	api := b.interne()
	for name, c := range map[string]struct {
		email, subtoken string
		set             func()
		cause           string
	}{
		"address":     {"first", good(), nil, "invalid mail address"},
		"no sub-key":  {firstMail, "", nil, "no sub-key"},
		"main key":    {firstMail, "AAAA-BBBB", nil, "unreadable sub-key"},
		"expired":     {firstMail, "a.b.c", nil, "refused or expired"},
		"permissions": {firstMail, bad("permissions", []string{"account", "wallet"}), nil, "refused or expired"},
		"addresses":   {firstMail, bad("urls", challengeURLs("x")), nil, "refused or expired"},
		"long life":   {firstMail, bad("expires_at", time.Now().Add(time.Hour).UTC().Format(time.RFC3339)), nil, "refused or expired"},
		"taken":       {"bench@exemple.test", good(), nil, "left unchanged"},
		"API down":    {firstMail, good(), func() { b.gw2.panne = 503 }, "API unavailable"},
		"deployed":    {firstMail, good(), func() { api.config.Origins = []string{"http://localhost:4321", "https://site.example"} }, "ALLOWED_ORIGINS"},
		"no origin":   {firstMail, good(), func() { api.config.Origins = nil }, "ALLOWED_ORIGINS"},
	} {
		config := api.config
		if c.set != nil {
			c.set()
		}
		password, log := b.start(c.email, c.subtoken)
		b.attendu(name+" : password", password, "")
		if !strings.Contains(log, c.cause) {
			t.Errorf("%s : %s", name, log)
		}
		api.config, b.gw2.panne = config, 0
	}
	b.attendu("nothing created", b.scan("SELECT count(*)::text FROM accounts WHERE gw2_id = 'ID-1'"), "0")

	// Address of another account, itself still initial or not.
	b.start(firstMail, good())
	b.joueur("ID-2", "Two.2222", "two@exemple.test")
	before := b.scan(accountState, "ID-2")
	password, _ := b.start("two@exemple.test", good())
	b.attendu("address of another account", password, "")
	b.attendu("other account unchanged", b.scan(accountState, "ID-2"), before)

	// Without settings, nothing happens, even with a password still initial.
	before = b.scan(accountState, "ID-1")
	api.config.InitialAccount = nil
	b.journal.Reset()
	api.ensureInitialAccount(b.Context())
	b.attendu("inactive", b.scan(accountState, "ID-1")+b.journal.String(), before)
}

func TestInitialAccountFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "account")
	os.WriteFile(file, []byte("first@exemple.test\na.b.c\n"), 0o600)
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("ACCOUNT_HASH_SECRET", strings.Repeat("s", minHashSecret))
	if c, err := readConfig(); err != nil || c.InitialAccount != nil {
		t.Error("active without settings", err)
	}
	t.Setenv("INITIAL_ACCOUNT_FILE", file)
	c, err := readConfig()
	if err != nil || c.InitialAccount == nil || *c.InitialAccount != (InitialAccount{firstMail, "a.b.c"}) {
		t.Error("settings not read", err)
	}
	if a := parseInitialAccount("first@exemple.test\n\n"); !slices.Equal([]string{a.Email, a.Subtoken}, []string{firstMail, ""}) {
		t.Error("missing sub-key")
	}
}
