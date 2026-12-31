package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http/httptest"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// fakeSMTP keeps the mails received. It requires STARTTLS and a password.
type fakeSMTP struct {
	sync.Mutex
	certificate tls.Certificate
	noTLS       bool // does not offer STARTTLS
	refused     bool // refuses every recipient, quoting the address
	mails       map[string][]string
}

func newFakeSMTP(t *testing.T) (*fakeSMTP, SMTPConfig) {
	t.Helper()
	// Test certificate of httptest, valid for 127.0.0.1.
	h := httptest.NewTLSServer(nil)
	defer h.Close()
	roots := x509.NewCertPool()
	roots.AddCert(h.Certificate())
	f := &fakeSMTP{certificate: h.TLS.Certificates[0], mails: map[string][]string{}}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f, SMTPConfig{Site: "https://site.example", Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port,
		User: "robot", Password: "secret-smtp", Sender: &mail.Address{Name: "Portail", Address: "robot@site.example"}, roots: roots}
}

func (f *fakeSMTP) serve(c net.Conn) {
	defer func() { c.Close() }()
	l := bufio.NewReader(c)
	say := func(s string) { io.WriteString(c, s+"\r\n") }
	say("220 bonjour")
	encrypted, authenticated, recipient := false, false, ""
	for {
		row, err := l.ReadString('\n')
		if err != nil {
			return
		}
		row = strings.TrimSpace(row)
		f.Lock()
		noTLS, refused := f.noTLS, f.refused
		f.Unlock()
		switch word, _, _ := strings.Cut(strings.ToUpper(row), " "); {
		case word == "EHLO" && !encrypted && !noTLS:
			say("250-ici\r\n250 STARTTLS")
		case word == "EHLO":
			say("250-ici\r\n250 AUTH PLAIN")
		case word == "STARTTLS" && !noTLS:
			say("220 allez")
			c = tls.Server(c, &tls.Config{Certificates: []tls.Certificate{f.certificate}})
			l, encrypted = bufio.NewReader(c), true
		case word == "AUTH" && encrypted:
			authenticated = strings.HasSuffix(row, base64.StdEncoding.EncodeToString([]byte("\x00robot\x00secret-smtp")))
			say("235 ok")
		case word == "MAIL" && authenticated:
			say("250 ok")
		case word == "RCPT" && refused:
			say("550 " + row + " inconnu")
		case word == "RCPT" && authenticated:
			recipient = strings.Trim(row[len("RCPT TO:"):], "<>")
			say("250 ok")
		case word == "DATA":
			say("354 allez")
			var text strings.Builder
			for {
				row, err := l.ReadString('\n')
				if err != nil {
					return
				}
				if row == ".\r\n" {
					break
				}
				text.WriteString(strings.TrimPrefix(row, "."))
			}
			f.Lock()
			f.mails[recipient] = append(f.mails[recipient], text.String())
			f.Unlock()
			say("250 ok")
		case word == "QUIT":
			say("221 adieu")
			return
		default:
			say("502 non")
		}
	}
}

func (f *fakeSMTP) mailCount(email string) int {
	f.Lock()
	defer f.Unlock()
	return len(f.mails[email])
}

// lastMail returns the subject, text and link of the last mail received.
func (b *accountBench) lastMail(email string) (subject, text, link string) {
	b.Helper()
	b.internalAPI().mailer.Wait()
	b.smtp.Lock()
	defer b.smtp.Unlock()
	l := b.smtp.mails[email]
	if len(l) == 0 {
		b.Fatal("no mail received")
	}
	m, err := mail.ReadMessage(strings.NewReader(l[len(l)-1]))
	if err != nil {
		b.Fatal(err)
	}
	body, _ := io.ReadAll(quotedprintable.NewReader(m.Body))
	subject, _ = new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
	if t := regexp.MustCompile(`https://site\.example/(?:compte/#lien|en/account/#link)=(\S+)`).FindSubmatch(body); t != nil {
		link = string(t[1])
	}
	return subject, string(body), link
}

// proofOf stands in for the browser's computation: the server only sees 32 bytes of it.
func proofOf(password string) string {
	h := sha256.Sum256([]byte(password))
	return base64url.EncodeToString(h[:])
}

func (b *accountBench) callStatus(method, path, token string, body any) string {
	b.Helper()
	j, _ := json.Marshal(body)
	code, v := b.call(method, path, token, j)
	if v["code"] == nil {
		return fmt.Sprint(code)
	}
	return fmt.Sprintf("%d %s", code, v["code"])
}

// player opens a verified account through the real journey and returns its
// password session. The password is "mdp".
func (b *accountBench) player(id, name, email string) string {
	b.Helper()
	code, _ := b.request(id, name, email, strings.ToLower(guildA))
	b.expect("account request", code, 202)
	_, _, link := b.lastMail(email)
	code, v := b.post("/api/email-links/confirm", "", map[string]string{"token": link, "password_proof": proofOf("mdp")})
	b.expect("confirmation", code, 201)
	b.sites[id] = fmt.Sprint(v["token"])
	return b.sites[id]
}

func (b *accountBench) signIn(email, password string) (int, map[string]any) {
	b.Helper()
	return b.post("/api/sessions", "", map[string]string{"email": email, "password_proof": proofOf(password)})
}

const vaultA = "v1.AAAAAAAAAAAAAAAA.AAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func TestVerifiedAccount(t *testing.T) {
	b := mountAccounts(t, nil)
	for _, fake := range []string{"", "a", "a@b", "é@exemple.test", "a@exemple.test\r\nBcc: c@exemple.test", "a b@exemple.test", "<a@exemple.test>", strings.Repeat("a", 250) + "@exemple.test"} {
		code, v := b.request("id-1", "Un.1111", fake, guildA)
		b.expect("address "+fake, fmt.Sprint(code, v["code"]), "400invalid_email")
	}
	b.expect("address refused: nothing recorded", b.scan("SELECT count(*)::text FROM accounts WHERE id <> $1", b.account), "0")
	code, v := b.request("id-1", "Un.1111", "  Un@Exemple.TEST ", guildA)
	b.expect("request", fmt.Sprint(code, v), "202 map[requested:true]")
	account := b.scan("SELECT id::text FROM accounts WHERE name = 'Un.1111'")
	subject, isText, link := b.lastMail("un@exemple.test")
	b.expect("subject", subject, "Confirmez votre adresse mail")
	b.expect("mail", strings.Contains(isText, "Un.1111") && strings.Contains(isText, "24 heures"), true)

	for range 2 {
		code, v := b.post("/api/email-links/preview", "", map[string]string{"token": link})
		b.expect("preview", fmt.Sprint(code, v["email"], v["account_name"], v["purpose"]), "200un@exemple.testUn.1111signup")
	}
	b.expect("unreadable proof", b.callStatus("POST", "/api/email-links/confirm", "", map[string]string{"token": link, "password_proof": "court"}), "400 bad_request")
	code, v = b.post("/api/email-links/confirm", "", map[string]string{"token": link, "password_proof": proofOf("mdp")})
	b.expect("confirmation", fmt.Sprint(code, v["account_name"], v["account_id"], v["verified"], v["scopes"]), "201Un.1111"+account+"true [upload manage]")
	if _, isText := v["account_id"].(string); !isText {
		t.Error("account_id must be a string")
	}
	site := fmt.Sprint(v["token"])
	b.expect("link reused", b.callStatus("POST", "/api/email-links/confirm", "", map[string]string{"token": link, "password_proof": proofOf("mdp")}), "403 invalid_link")
	b.expect("preview after use", b.callStatus("POST", "/api/email-links/preview", "", map[string]string{"token": link}), "403 invalid_link")

	// Verified account: refused whatever its guilds, and nothing changes.
	pc := b.createPairingCode(site, "PC")
	for _, g := range []string{guildA, "autre"} {
		code, v = b.request("id-1", "Neuf.1111", "neuf@exemple.test", g)
		b.expect("already verified", fmt.Sprint(code, v["code"]), "409already_verified")
	}
	b.expect("device untouched", b.callStatus("POST", "/api/logs", pc, nil), "422 invalid_log")
	b.expect("no mail", b.smtp.mailCount("neuf@exemple.test"), 0)
	w := httptest.NewRecorder()
	b.api.ServeHTTP(w, httptest.NewRequest("POST", "/api/connexions", strings.NewReader("{}")))
	b.expect("key sign-in removed", w.Code, 404)

	_, v = b.call("GET", "/api/account", site, nil)
	b.expect("profile", fmt.Sprint(v["account_id"], v["account_name"], v["verified"], v["email"], v["vault"], v["login_method"], v["guild_count"]), account+"Un.1111trueun@exemple.testfalsepassword1")
	fin, _ := time.Parse(time.RFC3339, fmt.Sprint(v["membership_expires_at"]))
	b.expect("end of the proof", time.Until(fin).Round(time.Hour), membershipDuration)

	// Sign-in by password.
	code, v = b.signIn(" UN@exemple.test", "mdp")
	b.expect("sign in", fmt.Sprint(code, v["verified"], v["account_id"], v["scopes"]), "201 true"+account+"[upload manage]")
	code, known := b.signIn("un@exemple.test", "faux")
	code2, unknown := b.signIn("personne@exemple.test", "faux")
	b.expect("answer, address known or not", fmt.Sprint(code, known), fmt.Sprint(code2, unknown))
	b.expect("refusal", fmt.Sprint(code, known["code"]), "403invalid_credentials")

	// Vault.
	b.expect("empty vault", b.callStatus("GET", "/api/vault", site, nil), "404 vault_empty")
	b.expect("clear vault", b.callStatus("PUT", "/api/vault", site, map[string]string{"vault": "AAAAAAAA-AAAA"}), "400 bad_request")
	b.expect("vault stored", b.callStatus("PUT", "/api/vault", site, map[string]string{"vault": vaultA}), 200)
	_, v = b.call("GET", "/api/vault", site, nil)
	b.expect("vault read back", v["vault"], vaultA)
	_, v = b.call("GET", "/api/account", site, nil)
	b.expect("vault in the profile", v["vault"], true)
	b.expect("vault erased", b.callStatus("DELETE", "/api/vault", site, nil), 200)
	b.expect("vault gone", b.callStatus("GET", "/api/vault", site, nil), "404 vault_empty")

	// Nothing secret, neither in the log nor in clear in the database.
	s := b.logOutput.String()
	for _, secret := range []string{"exemple.test", "1111", link, proofOf("mdp"), vaultA, "gw2h_", "secret-smtp"} {
		if strings.Contains(s, secret) {
			t.Errorf("sensitive data in the log: %s", secret)
		}
	}
	var n int
	b.db.QueryRow(context.Background(), "SELECT count(*) FROM accounts WHERE password_hash LIKE '19456$2$1$%' AND password_hash NOT LIKE '%' || $1 || '%'", proofOf("mdp")).Scan(&n)
	b.expect("Argon2id hash", n, 1)
}

// Any player with a verified account signs up, pairs a PC and uploads fights
// that everybody reads: without a guild, or with one this server never saw.
func TestAnyPlayer(t *testing.T) {
	for name, guilds := range map[string][]string{"no guild": nil, "any guild": {elsewhere}} {
		t.Run(name, func(t *testing.T) {
			b := mountAccounts(t, nil)
			const email = "un@exemple.test"
			code, _ := b.request("id-1", "Un.1111", email, guilds...)
			b.expect("request", code, 202)
			_, _, link := b.lastMail(email)
			code, v := b.post("/api/email-links/confirm", "", map[string]string{"token": link, "password_proof": proofOf("mdp")})
			b.expect("created", code, 201)
			site := fmt.Sprint(v["token"])
			_, v = b.call("GET", "/api/account", site, nil)
			b.expect("guild count", v["guild_count"], len(guilds))

			b.checkUpload(b.createPairingCode(site, "PC"), dayFight(1, "Un.1111@"+elsewhere), "202 1 false")
			b.checkUpload(site, dayFight(2, "Un.1111"), "202 2 false")
			b.drain()
			b.expect("fights, for a visitor", b.readable("", 3), "2 1")
			label := strings.Join(guilds, "") // represented without being a member: no label
			b.expect("labels", b.guildsOf(1)+" "+b.guildsOf(2), label+" "+label)
			b.expect("nothing to assign", b.unassigned(site), "0:")
			b.expect("foreign guild", b.callStatus("POST", "/api/assignments", site, map[string]any{"logs": []int{1}, "guild_id": guildC}), "409 not_assignable")
		})
	}
}

func TestEmailLinks(t *testing.T) {
	b := mountAccounts(t, nil)
	b.internalAPI().emailLimit.number = 100
	b.player("id-1", "Un.1111", "un@exemple.test")
	const two, three = "id-2", "id-3"
	names := map[string]string{two: "Deux.2222", three: "Trois.3333"}
	requestLink := func(id, email string) string {
		b.Helper()
		code, _ := b.request(id, names[id], email, guildA)
		b.expect("request", code, 202)
		_, _, link := b.lastMail(email)
		return link
	}
	previewPairing := func(link string) string {
		return b.callStatus("POST", "/api/email-links/preview", "", map[string]string{"token": link})
	}
	confirmEmailLink := func(link string) string {
		return b.callStatus("POST", "/api/email-links/confirm", "", map[string]string{"token": link, "password_proof": proofOf("mdp")})
	}

	previous := requestLink(two, "deux@exemple.test")
	newer := requestLink(two, "deux.bis@exemple.test")
	b.expect("a new link cancels the previous one", previewPairing(previous)+" "+previewPairing(newer), "403 invalid_link 200")

	// Address taken: same answer, a mail that says so, and the previous link cancelled
	// as with a free address.
	code, free := b.request(two, names[two], "libre@exemple.test", guildA)
	code2, inUse := b.request(three, names[three], "un@exemple.test", guildA)
	b.expect("identical answers", fmt.Sprint(code2, inUse), fmt.Sprint(code, free))
	subject, _, link := b.lastMail("un@exemple.test")
	b.expect("address-taken mail", subject+link, "Vous avez déjà un compte")
	pending := requestLink(three, "trois@exemple.test")
	requestLink(three, "un@exemple.test")
	b.expect("previous link cancelled", previewPairing(pending), "403 invalid_link")

	_, known := b.post("/api/password-resets", "", map[string]string{"email": "un@exemple.test"})
	_, unknown := b.post("/api/password-resets", "", map[string]string{"email": "personne@exemple.test"})
	b.expect("reset, identical answers", known, unknown)
	_, _, reset := b.lastMail("un@exemple.test")
	b.expect("unknown address: no mail", b.smtp.mailCount("personne@exemple.test"), 0)
	b.expect("reset link", reset != "", true)

	link = requestLink(two, "deux@exemple.test")
	b.exec("UPDATE email_links SET expires_at = now() - interval '1 second'")
	b.expect("expired link", previewPairing(link)+" "+confirmEmailLink(link), "403 invalid_link 403 invalid_link")
	b.expect("made-up link", confirmEmailLink("x"), "403 invalid_link")

	// Two accounts ask for the same address: the first to confirm gets it.
	b.internalAPI().accountEmailLimit.number = 100
	link2, link3 := requestLink(two, "partage@exemple.test"), requestLink(three, "partage@exemple.test")
	b.expect("first", confirmEmailLink(link2), 201)
	b.expect("second", confirmEmailLink(link3), "409 email_taken")
	b.expect("link consumed anyway", confirmEmailLink(link3), "403 invalid_link")
}

func TestPassword(t *testing.T) {
	b := mountAccounts(t, nil)
	site := b.player("id-1", "Un.1111", "un@exemple.test")
	_, v := b.signIn("un@exemple.test", "mdp")
	other := fmt.Sprint(v["token"])
	pc := b.createPairingCode(site, "PC")
	b.callStatus("PUT", "/api/vault", site, map[string]string{"vault": vaultA})
	change := func(current string, vault any) string {
		return b.callStatus("PUT", "/api/password", site, map[string]any{"password_proof": proofOf(current), "new_password_proof": proofOf("neuf"), "vault": vault})
	}
	b.expect("wrong password", change("faux", nil), "403 invalid_credentials")
	b.expect("vault left out", b.callStatus("PUT", "/api/password", site, map[string]any{"password_proof": proofOf("mdp"), "new_password_proof": proofOf("neuf")}), "400 bad_request")
	b.expect("unreadable vault", change("mdp", "x"), "400 bad_request")
	b.expect("other session untouched", b.callStatus("GET", "/api/account", other, nil), 200)

	newer := strings.Replace(vaultA, "v1.A", "v1.B", 1)
	b.callStatus("POST", "/api/password-resets", "", map[string]string{"email": "un@exemple.test"})
	_, _, link := b.lastMail("un@exemple.test")
	b.expect("change", change("mdp", newer), 200)
	b.expect("reset link cancelled", b.callStatus("POST", "/api/email-links/preview", "", map[string]string{"token": link}), "403 invalid_link")
	_, v = b.call("GET", "/api/vault", site, nil)
	b.expect("vault replaced", v["vault"], newer)
	b.expect("other session closed", b.callStatus("GET", "/api/account", other, nil), "401 invalid_token")
	b.expect("device kept", b.callStatus("POST", "/api/logs", pc, nil), "422 invalid_log")
	code, _ := b.signIn("un@exemple.test", "mdp")
	b.expect("old password", code, 403)
	code, _ = b.signIn("un@exemple.test", "neuf")
	b.expect("new password", code, 201)

	// Forgotten password: the vault and every site session are dropped.
	b.callStatus("POST", "/api/password-resets", "", map[string]string{"email": "un@exemple.test"})
	_, text, link := b.lastMail("un@exemple.test")
	b.expect("reset mail", strings.Contains(text, "1 heure"), true)
	_, v = b.post("/api/email-links/preview", "", map[string]string{"token": link})
	b.expect("purpose", v["purpose"], passwordResetPurpose)
	code, v = b.post("/api/email-links/confirm", "", map[string]string{"token": link, "password_proof": proofOf("encore")})
	b.expect("password reset", code, 201)
	b.expect("old session", b.callStatus("GET", "/api/account", site, nil), "401 invalid_token")
	site = fmt.Sprint(v["token"])
	b.expect("vault lost", b.callStatus("GET", "/api/vault", site, nil), "404 vault_empty")
	b.expect("device kept after the reset", b.callStatus("POST", "/api/logs", pc, nil), "422 invalid_log")
	code, _ = b.signIn("un@exemple.test", "encore")
	b.expect("password reset done", code, 201)
}

func TestDeletion(t *testing.T) {
	b := mountAccounts(t, nil)
	checkEmpty := func(what string, listTokens ...string) {
		b.Helper()
		for _, j := range listTokens {
			b.expect(what+": access closed", b.callStatus("GET", "/api/logs/1", j, nil), "401 invalid_token")
		}
		var n int
		b.db.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM accounts WHERE id <> $1 AND (email IS NOT NULL OR password_hash IS NOT NULL OR vault IS NOT NULL))
			+ (SELECT count(*) FROM account_guilds WHERE account_id <> $1) + (SELECT count(*) FROM email_links)`, b.account).Scan(&n)
		b.expect(what+": data left", n, 0)
	}
	site := b.player("id-1", "Un.1111", "un@exemple.test")
	var account string
	b.db.QueryRow(context.Background(), "SELECT id::text FROM accounts WHERE name = 'Un.1111'").Scan(&account)
	pc := b.createPairingCode(site, "PC")
	b.callStatus("PUT", "/api/vault", site, map[string]string{"vault": vaultA})
	b.callStatus("POST", "/api/password-resets", "", map[string]string{"email": "un@exemple.test"})
	b.lastMail("un@exemple.test")
	b.expect("wrong password", b.callStatus("POST", "/api/account/deletion", site, map[string]string{"password_proof": proofOf("faux")}), "403 invalid_credentials")
	b.expect("deletion", b.callStatus("POST", "/api/account/deletion", site, map[string]string{"password_proof": proofOf("mdp")}), 200)
	checkEmpty("deletion", site, pc)

	// Same row, unverified again; the address is free.
	b.internalAPI().emailLimit.number, b.internalAPI().emailLimit.buckets = 100, nil
	b.request("id-1", "Un.1111", "un@exemple.test", guildA)
	b.internalAPI().mailer.Wait()
	b.expect("account found again", b.scan("SELECT id || ' ' || (password_hash IS NOT NULL) FROM accounts WHERE name = 'Un.1111'"), account+" false")
	site = b.player("id-1", "Un.1111", "un@exemple.test")
	pc = b.createPairingCode(site, "PC")
	if err := b.db.detachByName(context.Background(), "Un.1111"); err != nil {
		t.Fatal(err)
	}
	checkEmpty("command line", site, pc)
	if b.db.detachByName(context.Background(), "Personne.0000") == nil {
		t.Error("unknown account accepted")
	}
}

const (
	guildC    = "BBBBBBBB-0000-0000-0000-000000000002"
	elsewhere = "CCCCCCCC-0000-0000-0000-000000000003"
	zeroGuild = "00000000-0000-0000-0000-000000000000"
)

// member opens a verified account with these guilds, and pairs a PC.
func (b *accountBench) member(id, name string, guilds ...string) (site, pc string) {
	b.Helper()
	site = b.player(id, name, id+"@exemple.test")
	code, _ := b.prove(id, name, guilds...) // instead of those of "player"
	b.expect("proof", code, 200)
	return site, b.createPairingCode(site, "PC")
}

func (b *accountBench) checkUpload(token, content, want string) {
	b.Helper()
	code, v := b.call("POST", "/api/logs", token, []byte("EVTC"+content))
	b.expect("upload", fmt.Sprint(code, v["id"], v["duplicate"]), want)
}

// fightsOf returns the fights that belong to a guild, the most recent first.
func (b *accountBench) fightsOf(guild string) string {
	b.Helper()
	return b.scan(`SELECT coalesce(string_agg(id::text, ' ' ORDER BY started_at DESC, id DESC), '') FROM fights
		WHERE EXISTS (SELECT 1 FROM logs l JOIN uploads u ON u.log_id = l.id WHERE l.fight_id = fights.id AND u.guild_id = $1)`, guild)
}

// guildsOf returns the guilds of a fight, empty if it has none.
func (b *accountBench) guildsOf(fight int) string {
	b.Helper()
	return b.scan(`SELECT coalesce(string_agg(DISTINCT u.guild_id, ' '), '') FROM logs l JOIN uploads u ON u.log_id = l.id WHERE l.fight_id = $1`, fight)
}

// readable compares the list, its pages and the fights 0 to n, and returns the
// fights this token reads, or a visitor without one.
func (b *accountBench) readable(token string, n int) string {
	b.Helper()
	s := " "
	for page := 1; ; page++ {
		code, v := b.call("GET", fmt.Sprintf("/api/fights?per_page=1&page=%d", page), token, nil)
		b.expect("list", code, 200)
		l, _ := v["fights"].([]any)
		if len(l) == 0 {
			b.expect("total", v["total"], page-1)
			break
		}
		s += fmt.Sprint(l[0].(map[string]any)["id"], " ")
	}
	for id := range n + 1 {
		wanted := 404
		if strings.Contains(s, fmt.Sprintf(" %d ", id)) {
			wanted = 200
		}
		code, _ := b.call("GET", fmt.Sprint("/api/fights/", id), token, nil)
		b.expect(fmt.Sprint("fight ", id), code, wanted)
		code, _ = b.call("GET", fmt.Sprint("/api/fights/", id, "/details"), token, nil)
		b.expect(fmt.Sprint("details ", id), code, wanted)
	}
	return strings.TrimSpace(s)
}

func dayFight(n int, players ...string) string {
	return fightEI(7, true, fmt.Sprintf("2026-01-%02d 20:00:00 +00:00", n), 9000, players...)
}

func TestRepresentedGuild(t *testing.T) {
	b := mountAccounts(t, nil)
	one, pcOne := b.member("id-1", "Un.1111", strings.ToLower(guildA))
	two, _ := b.member("id-2", "Deux.2222", guildC)
	three, pcThree := b.member("id-3", "Trois.3333", guildC, guildA)
	everyone := []string{"x.1@" + guildC, "x.2@" + elsewhere}
	for i, tc := range []struct{ pc, me string }{
		{pcOne, "Un.1111@" + strings.ToLower(guildA)}, // 1: the sender's own, ignoring case
		{pcOne, "Un.1111@" + guildC},                  // 2: not a member of it: the sender's only guild
		{pcOne, "Un.1111@" + elsewhere},               // 3 : unknown to this server: his only guild
		{pcOne, "Un.1111"},                            // 4: missing value
		{pcOne, "Un.1111@"},                           // 5: empty
		{pcOne, "Un.1111@" + zeroGuild},               // 6: all zeros
		{pcOne, "x.3@" + guildC},                      // 7: sender absent from the log
		{pcThree, "Trois.3333@" + guildC},             // 8: member of both, represents C
		{pcThree, "Trois.3333@" + guildA},             // 9: represents A
		{pcThree, "Trois.3333"},                       // 10: two guilds, none represented: unassigned
		{pcThree, "x.3"},                              // 11: two guilds, absent from the log: unassigned
		{two, "Deux.2222@" + guildC},                  // 12: from the site
	} {
		b.checkUpload(tc.pc, dayFight(i+1, append(everyone, tc.me)...), fmt.Sprint(202, " ", i+1, " false"))
	}
	b.expect("before conversion", b.readable("", 12), "")
	b.expect("own waiting log", b.callStatus("GET", "/api/logs/1", one, nil), 200)
	b.expect("someone else's", b.callStatus("GET", "/api/logs/8", one, nil), "404 log_not_found")
	b.drain()
	b.expect("guild A", b.fightsOf(guildA), "9 7 6 5 4 3 2 1")
	b.expect("guild C", b.fightsOf(guildC), "12 8")
	b.expect("to be assigned", b.guildsOf(10)+b.guildsOf(11), "")
	for reader, token := range map[string]string{"visitor": "", "device": pcOne, "session": one} {
		b.expect("every fight, for a "+reader, b.readable(token, 13), "12 11 10 9 8 7 6 5 4 3 2 1")
	}
	b.expect("log of another member of the guild", b.callStatus("GET", "/api/logs/9", one, nil), "404 log_not_found")
	b.expect("own log, unassigned fight", b.callStatus("GET", "/api/logs/10", three, nil), 200)
	_, private := b.call("GET", "/api/logs/8", one, nil)
	_, unknown := b.call("GET", "/api/logs/99", one, nil)
	b.expect("private like unknown", private, unknown)
	var raw string
	b.db.QueryRow(context.Background(), "SELECT represented_guilds->>'Un.1111' FROM logs WHERE id = 1").Scan(&raw)
	b.expect("represented guild kept as is", raw, strings.ToLower(guildA))

	// A log already assigned no longer changes.
	b.prove("id-1", "Un.1111", guildC)
	b.checkUpload(pcOne, dayFight(4, append(everyone, "Un.1111")...), "200 4 true")
	b.expect("assignment kept", b.guildsOf(4), guildA)
}

func TestDuplicatesAndDepartures(t *testing.T) {
	b := mountAccounts(t, nil)
	one, pcOne := b.member("id-1", "Un.1111", guildA)
	_, pcTwo := b.member("id-2", "Deux.2222", guildC, guildA)
	_, pcThree := b.member("id-3", "Trois.3333", guildA, guildC)
	trio := []string{"Un.1111@" + guildA, "Deux.2222@" + guildC, "Trois.3333@" + elsewhere}

	// 1: duplicate while waiting. 2: after the conversion. 3: guild
	// foreign to a member of two guilds, hence unassigned.
	b.checkUpload(pcOne, dayFight(1, trio...), "202 1 false")
	b.checkUpload(pcTwo, dayFight(1, trio...), "200 1 true")
	b.checkUpload(pcOne, dayFight(2, trio...), "202 2 false")
	b.checkUpload(pcThree, dayFight(3, trio...), "202 3 false")
	b.prove("id-2", "Deux.2222", guildC) // that upload stays frozen
	b.drain()
	b.expect("guild A", b.fightsOf(guildA), "2 1")
	b.expect("guild C", b.fightsOf(guildC), "1")
	b.checkUpload(pcTwo, dayFight(2, trio...), "200 2 true")
	b.checkUpload(pcThree, dayFight(2, trio...), "200 2 true")
	b.checkUpload(pcOne, dayFight(3, trio...), "200 3 true")
	b.expect("guild A, with the duplicates", b.fightsOf(guildA), "3 2 1")
	b.expect("guild C, with the duplicates", b.fightsOf(guildC), "2 1")

	// Same fight, another file: the guilds are combined.
	b.checkUpload(pcTwo, fightEI(7, false, "2026-01-03 20:00:01 +00:00", 8000, "Un.1111", "Deux.2222@"+guildC, "Trois.3333"), "202 4 false")
	b.drain()
	b.expect("merged fight", b.fightsOf(guildC)+" / "+b.fightsOf(guildA), "3 2 1 / 3 2 1")

	// The sender changes name, then guild, between the upload and the conversion.
	b.checkUpload(pcOne, dayFight(5, "Un.1111@"+guildA, "x.1"), "202 5 false")
	b.prove("id-1", "Neuf.1111", guildC)
	b.drain()
	four, _ := b.member("id-4", "Quatre.4444", guildA)
	b.expect("kept by the guild", b.fightsOf(guildA), "4 3 2 1")
	b.expect("nothing more for the new guild", b.fightsOf(guildC), "3 2 1")

	// Account deletion: its fights stay with its guild.
	b.expect("deletion", b.callStatus("POST", "/api/account/deletion", one, map[string]string{"password_proof": proofOf("mdp")}), 200)
	b.expect("fights kept", b.fightsOf(guildA), "4 3 2 1")

	// An old proof does not hide a fight.
	b.exec("UPDATE accounts SET membership_verified_at = now() - interval '31 days'")
	b.expect("stale proof", b.readable(four, 5), "4 3 2 1")
	b.expect("someone else's log", b.callStatus("GET", "/api/logs/3", four, nil), "404 log_not_found")
}

func (b *accountBench) unassigned(token string) string {
	b.Helper()
	code, v := b.call("GET", "/api/assignments", token, nil)
	b.expect("unassigned list", code, 200)
	s := fmt.Sprint(v["total"], ":")
	for _, c := range v["fights"].([]any) {
		c := c.(map[string]any)
		s += fmt.Sprintf(" %v(%d)", c["log_id"], len(c["guild_ids"].([]any)))
	}
	return s
}

func TestAssignment(t *testing.T) {
	const guildD = "DDDDDDDD-0000-0000-0000-000000000004"
	b := mountAccounts(t, func(conf *Config) {
		conf.DatabaseURL = withPool(conf.DatabaseURL, parallelPool)
	})
	one, pcOne := b.member("id-1", "Un.1111", guildA, guildC)
	two, pcTwo := b.member("id-2", "Deux.2222", guildA, guildC, guildD)
	three, _ := b.member("id-3", "Trois.3333", guildA)
	choose := func(token, g string, logs ...int) string {
		b.Helper()
		return b.callStatus("POST", "/api/assignments", token, map[string]any{"logs": logs, "guild_id": g})
	}
	for i := range 6 {
		b.checkUpload(pcOne, dayFight(i+1, "Un.1111@"+elsewhere, "Deux.2222"), fmt.Sprint("202 ", i+1, " false"))
	}
	b.checkUpload(pcTwo, dayFight(1, "Un.1111@"+elsewhere, "Deux.2222"), "200 1 true")
	b.expect("not converted yet", b.unassigned(one), "0:")
	b.expect("choice before conversion", choose(one, guildA, 1), "409 not_assignable")
	b.drain()
	b.expect("list", b.unassigned(one), "6: 6(2) 5(2) 4(2) 3(2) 2(2) 1(2)")
	b.expect("each their own", b.unassigned(two), "1: 1(3)")
	b.expect("nothing to assign", b.unassigned(three), "0:")
	_, v := b.call("GET", "/api/assignments", one, nil)
	c := v["fights"].([]any)[5].(map[string]any)
	b.expect("recognisable fight", fmt.Sprint(c["boss_name"], c["result"], c["started_at"], c["duration_ms"]), "Bossdown2026-01-01T20:00:00Z9000")

	b.expect("list refused", b.callStatus("GET", "/api/assignments", pcOne, nil), "403 insufficient_scope")
	b.expect("choice refused", choose(pcOne, guildA, 1), "403 insufficient_scope")
	b.expect("guild not a candidate at upload", choose(one, guildD, 1), "409 not_assignable")
	b.expect("foreign guild", choose(one, elsewhere, 1), "409 not_assignable")
	b.expect("someone else's log", choose(three, guildA, 2), "409 not_assignable")
	b.expect("a single wrong one: nothing is assigned", choose(one, guildA, 2, 3, 99), "409 not_assignable")
	b.expect("empty list", choose(one, guildA), "400 bad_request")
	b.expect("untouched", b.unassigned(one), "6: 6(2) 5(2) 4(2) 3(2) 2(2) 1(2)")

	b.expect("several fights", choose(one, strings.ToLower(guildA), 2, 3, 3), 200)
	b.expect("only once", choose(one, guildC, 3), "409 not_assignable")
	b.expect("given to the guild", b.fightsOf(guildA), "3 2")
	b.checkUpload(pcOne, dayFight(2, "Un.1111@"+elsewhere, "Deux.2222"), "200 2 true")
	b.expect("sent again, the choice stays", b.guildsOf(2), guildA)
	b.expect("choice of the other sender", choose(two, guildD, 1), 200)
	b.expect("no effect on the first one", b.unassigned(one), "4: 6(2) 5(2) 4(2) 1(2)")

	// Two different choices at the same time: only one wins.
	var g sync.WaitGroup
	var m sync.Mutex
	codes := map[string]int{}
	for i := range 10 {
		g.Go(func() {
			c := choose(one, []string{guildA, guildC}[i%2], 4, 5)
			m.Lock()
			codes[c]++
			m.Unlock()
		})
	}
	g.Wait()
	b.expect("double choice", fmt.Sprint(codes), "map[200:1 409 not_assignable:9]")

	// Stale proof, then guild left: only one remains, it is chosen automatically.
	b.exec("UPDATE accounts SET membership_verified_at = now() - interval '31 days' WHERE name = 'Un.1111'")
	b.expect("stale proof", choose(one, guildA, 1), "403 membership_expired")
	b.expect("stale list", b.callStatus("GET", "/api/assignments", one, nil), "403 membership_expired")
	b.prove("id-1", "Un.1111", guildA, guildD)
	b.expect("nothing left to assign", b.unassigned(one), "0:")
	b.expect("automatic choice", b.guildsOf(6), guildA)

	// No candidate left: nothing is asked.
	b.checkUpload(pcTwo, dayFight(8, "x.1"), "202 7 false")
	b.drain()
	b.prove("id-2", "Deux.2222")
	b.expect("left everything", b.unassigned(two), "0:")
	b.expect("fight without a guild", b.guildsOf(7), "")
	b.expect("readable anyway", b.callStatus("GET", "/api/fights/7", "", nil), 200)

	// Guild left before the conversion: the list settles what has one choice left.
	b.prove("id-2", "Deux.2222", guildA, guildC)
	b.expect("back", b.unassigned(two), "1: 7(2)")
	b.checkUpload(pcTwo, dayFight(9, "x.1"), "202 8 false")
	b.prove("id-2", "Deux.2222", guildA)
	b.expect("settled by the proof", b.guildsOf(7), guildA)
	b.drain()
	b.expect("converted after the proof", b.guildsOf(8), "")
	b.expect("guild left", b.unassigned(two), "0:")
	b.expect("settled by the list", b.guildsOf(8), guildA)
}

// The same file, sent by members of two guilds while it is being
// converted, belongs to both whatever the order.
func TestSimultaneousDuplicates(t *testing.T) {
	b := mountAccounts(t, func(c *Config) { c.DatabaseURL = withPool(c.DatabaseURL, parallelPool) })
	_, one := b.member("id-1", "Un.1111", guildA, guildC)
	_, two := b.member("id-2", "Deux.2222", guildA, guildC)
	done := make(chan struct{})
	var conversion, g sync.WaitGroup
	conversion.Go(func() {
		for {
			select {
			case <-done:
				b.drain()
				return
			default:
				b.drain()
			}
		}
	})
	for i := range 20 {
		content := []byte("EVTC" + dayFight(i+1, "Un.1111@"+guildA, "Deux.2222@"+guildC))
		for _, pc := range []string{one, two, one, two} {
			g.Go(func() {
				time.Sleep(time.Duration(i) * 10 * time.Millisecond)
				if code, _ := b.call("POST", "/api/logs", pc, content); code != 200 && code != 202 {
					t.Errorf("upload: %d", code)
				}
			})
		}
	}
	g.Wait()
	close(done)
	conversion.Wait()
	var fights, a, c int
	b.db.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM fights), count(*) FILTER (WHERE account_name = 'Un.1111' AND guild_id = $1),
		count(*) FILTER (WHERE account_name = 'Deux.2222' AND guild_id = $2) FROM uploads`, guildA, guildC).Scan(&fights, &a, &c)
	b.expect("fights, uploads to A, uploads to C", fmt.Sprint(fights, a, c), "20 20 20")
}

func TestMembership(t *testing.T) {
	b := mountAccounts(t, nil)
	site := b.player("id-1", "Un.1111", "un@exemple.test")
	pc := b.createPairingCode(site, "PC")
	b.exec("UPDATE accounts SET membership_verified_at = now() - interval '31 days'")
	b.expect("stale proof", b.callStatus("GET", "/api/assignments", site, nil), "403 membership_expired")
	b.expect("reading still allowed", b.callStatus("GET", "/api/fights", site, nil), 200)
	code, v := b.call("POST", "/api/logs", pc, []byte("EVTC1"))
	b.expect("upload still allowed", code, 202)
	b.expect("own log", b.callStatus("GET", fmt.Sprintf("/api/logs/%v", v["id"]), site, nil), 200)

	prove := func(id string, guilds ...string) (int, map[string]any) {
		challenge, fin := b.challenge()
		return b.post("/api/membership", site, map[string]string{"challenge": challenge, "subtoken": b.subtoken(challenge, fin, id, "Un.2222", guildList(guilds), nil)})
	}
	code, v = prove("id-9", guildA)
	b.expect("someone else's key", fmt.Sprint(code, v["code"]), "409different_account")
	b.expect("still stale", b.callStatus("GET", "/api/assignments", site, nil), "403 membership_expired")
	code, v = prove("id-1", guildA)
	b.expect("proof", fmt.Sprint(code, v["account_name"], v["guild_count"], v["login_method"]), "200Un.22221password")
	b.expect("assignment restored", b.callStatus("GET", "/api/assignments", site, nil), 200)

	// A proof no longer extends a device: only an accepted upload does.
	expired := b.createPairingCode(site, "Vieux PC")
	b.exec("UPDATE tokens SET expires_at = now() + interval '1 hour' WHERE name = 'PC'")
	b.exec("UPDATE tokens SET expires_at = now() - interval '1 second' WHERE name = 'Vieux PC'")
	extended := func() (long bool) {
		b.db.QueryRow(context.Background(), "SELECT expires_at > now() + interval '47 hours' FROM tokens WHERE name = 'PC'").Scan(&long)
		return
	}
	prove("id-1", guildA)
	b.expect("not extended by a proof", extended(), false)
	b.expect("expired device", b.callStatus("POST", "/api/logs", expired, nil), "401 invalid_token")

	code, v = prove("id-1")
	b.expect("departure", fmt.Sprint(code, v["guild_count"]), "200 0")
	b.expect("nothing to assign", b.unassigned(site), "0:")
	b.expect("upload without a guild", b.callStatus("POST", "/api/logs", pc, nil), "422 invalid_log")
	code, _ = b.call("POST", "/api/logs", pc, []byte("EVTC1"))
	b.expect("extended without a guild", fmt.Sprint(code, extended()), "200 true")
	b.expect("device kept", b.callStatus("GET", "/api/logs/1", pc, nil), 200)
}

// The right to upload is read again at each upload, whatever the token's scopes.
func TestUnverifiedUpload(t *testing.T) {
	b := mountAccounts(t, nil)
	b.request("id-1", "Un.1111", "un@exemple.test", guildA)
	b.internalAPI().mailer.Wait()
	var account int64
	b.db.QueryRow(context.Background(), "SELECT id FROM accounts WHERE name = 'Un.1111'").Scan(&account)
	_, pc, err := createToken(context.Background(), b.db, "device", &account, "PC", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	b.expect("unverified account", b.callStatus("POST", "/api/logs", pc, nil), "403 account_not_verified")
	b.exec("UPDATE accounts SET email = 'un@exemple.test', password_hash = 'x' WHERE id = $1", account)
	b.expect("verified account", b.callStatus("POST", "/api/logs", pc, nil), "422 invalid_log")

	// Account deleted between the check and the write: nothing is stored.
	b.checkUpload(pc, dayFight(1, "Un.1111"), "202 1 false")
	b.exec("UPDATE accounts SET email = NULL, password_hash = NULL WHERE id = $1", account)
	err = pgx.BeginFunc(context.Background(), b.db, func(tx pgx.Tx) error {
		return b.internalAPI().recordUpload(context.Background(), tx, 1, Token{Account: &account, Verified: true})
	})
	b.expect("deleted during the upload", err, errNotVerified)
}

func TestConcurrency(t *testing.T) {
	b := mountAccounts(t, func(c *Config) { c.DatabaseURL = withPool(c.DatabaseURL, parallelPool) })
	// One link, confirmed ten times at once.
	b.request("id-1", "Un.1111", "un@exemple.test", guildA)
	_, _, link := b.lastMail("un@exemple.test")
	links := []string{}
	for range 10 {
		links = append(links, link)
	}
	confirmEmailLink := func(links []string) string {
		var g sync.WaitGroup
		var m sync.Mutex
		codes := map[string]int{}
		for _, link := range links {
			g.Go(func() {
				c := b.callStatus("POST", "/api/email-links/confirm", "", map[string]string{"token": link, "password_proof": proofOf("mdp")})
				m.Lock()
				codes[c]++
				m.Unlock()
			})
		}
		g.Wait()
		return fmt.Sprint(codes)
	}
	b.expect("one link", confirmEmailLink(links), "map[201:1 403 invalid_link:9]")

	// One address, confirmed by five accounts at once.
	b.internalAPI().emailLimit.number = 100
	links = nil
	for i := range 5 {
		b.request(fmt.Sprint("autre-", i), fmt.Sprint("Autre.", i), "partage@exemple.test", guildA)
		_, _, link := b.lastMail("partage@exemple.test")
		links = append(links, link)
	}
	b.expect("one address", confirmEmailLink(links), "map[201:1 409 email_taken:4]")
}

func TestMailRate(t *testing.T) {
	b := mountAccounts(t, nil)
	b.internalAPI().signinLimit.number = 2
	for _, email := range []string{"personne@exemple.test", "autre@exemple.test"} {
		for i, want := range []string{"202", "202", "202", "429 rate_limited"} {
			b.expect(fmt.Sprint("reset ", i), b.callStatus("POST", "/api/password-resets", "", map[string]string{"email": email}), want)
		}
		for i, want := range []int{403, 403, 429} {
			code, _ := b.signIn(email, "x")
			b.expect(fmt.Sprint("sign in ", i), code, want)
		}
	}
	for i := range 6 {
		want := "202 <nil>"
		if i == 5 {
			want = "429 rate_limited"
		}
		code, v := b.request("id-1", "Un.1111", fmt.Sprintf("a%d@exemple.test", i), guildA)
		b.expect("different addresses, same account", fmt.Sprintf("%d %v", code, v["code"]), want)
	}
	b.internalAPI().mailer.Wait()
}

func TestMailFailures(t *testing.T) {
	b := mountAccounts(t, nil)
	b.smtp.refused = true
	b.request("id-1", "Un.1111", "un@exemple.test", guildA)
	b.internalAPI().mailer.Wait()
	b.smtp.Lock()
	b.smtp.refused, b.smtp.noTLS = false, true
	b.smtp.Unlock()
	b.request("id-1", "Un.1111", "un@exemple.test", guildA)
	b.internalAPI().mailer.Wait()
	s := b.logOutput.String()
	b.expect("failures logged", strings.Contains(s, "send: code 550") && strings.Contains(s, "STARTTLS: code 502"), true)
	b.expect("address absent from the log", strings.Contains(s, "exemple.test"), false)
	b.expect("without TLS, no mail", b.smtp.mailCount("un@exemple.test"), 0)

	closed := mountAccounts(t, func(c *Config) { c.SMTP = SMTPConfig{} })
	code, v := closed.request("id-1", "Un.1111", "un@exemple.test", guildA)
	closed.expect("sign-up closed", fmt.Sprint(code, v["code"]), "503email_disabled")
	closed.expect("challenge not consumed", closed.scan("SELECT count(*)::text FROM challenges"), "1")
	closed.expect("reset closed", closed.callStatus("POST", "/api/password-resets", "", map[string]string{"email": "un@exemple.test"}), "503 email_disabled")
	closed.expect("the rest works", closed.callStatus("GET", "/api/fights", closed.token, nil), 200)
}

func TestSMTPConfig(t *testing.T) {
	base := map[string]string{"SITE_URL": "https://site.example/", "SMTP_HOST": "smtp.example", "SMTP_FROM": "Portail <robot@site.example>"}
	for what, tc := range map[string]struct {
		overrides map[string]string
		ok        bool
	}{
		"complete": {nil, true}, "disabled": {map[string]string{"SMTP_HOST": "", "SITE_URL": ""}, true},
		"missing site": {map[string]string{"SITE_URL": ""}, false}, "http site": {map[string]string{"SITE_URL": "http://site.example"}, false},
		"local site": {map[string]string{"SITE_URL": "http://localhost:4321"}, true}, "no sender": {map[string]string{"SMTP_FROM": ""}, false},
		"booby-trapped sender": {map[string]string{"SMTP_FROM": "a@b.example\r\nBcc: c@d.example"}, false},
		"user alone":           {map[string]string{"SMTP_USER": "u"}, false},
		"password without TLS": {map[string]string{"SMTP_USER": "u", "SMTP_PASSWORD": "m", "SMTP_DISABLE_TLS": "true"}, false},
	} {
		for _, n := range []string{"SITE_URL", "SMTP_HOST", "SMTP_FROM", "SMTP_USER", "SMTP_PASSWORD", "SMTP_PASSWORD_FILE", "SMTP_DISABLE_TLS"} {
			v, overridden := tc.overrides[n]
			if !overridden {
				v = base[n]
			}
			t.Setenv(n, v)
		}
		c, err := readSMTPConfig(587)
		if (err == nil) != tc.ok {
			t.Errorf("%s : %v", what, err)
		}
		if what == "complete" && c.Site != "https://site.example" {
			t.Errorf("site: %s", c.Site)
		}
	}
	if !isLocalAddress(&net.TCPAddr{IP: net.IPv4(10, 1, 2, 3), Port: 25}) || isLocalAddress(&net.TCPAddr{IP: net.IPv4(203, 0, 113, 1), Port: 25}) {
		t.Error("local address wrongly recognised")
	}
}

// TestMigrationFromV1 starts from a database of the previous version, with data.
func TestMigrationFromV1(t *testing.T) {
	ctx, address, dir := context.Background(), emptyDatabase(t), t.TempDir()
	c, err := pgx.Connect(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	content := []byte("EVTC" + fightEI(7, true, "2026-01-01 20:00:00 +00:00", 9000, "a.1"))
	os.MkdirAll(filepath.Join(dir, "logs"), 0o700)
	os.WriteFile(filepath.Join(dir, "logs", "a.evtc"), content, 0o600)
	adminLog := []byte("EVTC" + dayFight(2, "Un.1111@"+guildA)) // sent with the admin token
	os.WriteFile(filepath.Join(dir, "logs", "b.evtc"), adminLog, 0o600)
	for _, query := range []string{
		"CREATE TABLE migrations (version integer PRIMARY KEY, faite_le timestamptz NOT NULL DEFAULT now())", migrations[0], "INSERT INTO migrations (version) VALUES (1)",
		"INSERT INTO comptes (gw2_id, nom, verifie_le) VALUES ('ID-1', 'Un.1111', now())",
		"INSERT INTO jetons (genre, nom, portees, empreinte) VALUES ('admin', 'A', '{envoi,lecture}', '" + hashSecret("admin") + "')",
		"INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le) VALUES ('site', 1, 'S', '{envoi,lecture,gestion}', '" + hashSecret("site") + "', now() + interval '1 day')",
		"INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le) VALUES ('appareil', 1, 'P', '{envoi}', '" + hashSecret("pc") + "', now() + interval '1 day')",
		"INSERT INTO codes VALUES ('x', 2, now() + interval '1 minute')",
		`INSERT INTO combats (boss_id, boss_nom, resultat, cm, cm_legendaire, echelle, debut, duree_ms, cibles, comptes, log_id)
			VALUES (7, 'Boss', 'down', true, false, 97, '2026-01-01 20:00:00+00', 9000, '[]', 'a.1', 1)`,
		"INSERT INTO joueurs (combat_id, compte, personnage, specialisation, groupe) VALUES (1, 'a.1', 'P', 'Herald', 1)",
		"INSERT INTO logs (sha256, chemin, taille, jeton_id, etat, combat_id) VALUES ('" + hashSecret(string(content)) + "', 'logs/a.evtc', 1, 2, 'termine', 1)",
		"INSERT INTO logs (sha256, chemin, taille, jeton_id) VALUES ('" + hashSecret(string(adminLog)) + "', 'logs/b.evtc', 1, 1)",
	} {
		if _, err := c.Exec(ctx, query); err != nil {
			t.Fatalf("%v : %.60s", err, query)
		}
	}
	b := mountAccounts(t, func(conf *Config) { conf.DatabaseURL, conf.DataDir = address, dir })
	for _, j := range []string{"admin", "site", "pc"} {
		b.expect("revoked token "+j, b.callStatus("GET", "/api/logs/1", j, nil), "401 invalid_token")
	}
	site := b.player("id-1", "Un.1111", "un@exemple.test")
	_, v := b.call("GET", "/api/account", site, nil)
	b.expect("same account", v["account_id"], 1)

	b.drain()
	// The account had no known guild at upload: sending the log again is enough.
	b.expect("old fight without a guild", b.guildsOf(1), "")
	b.checkUpload(site, strings.TrimPrefix(string(content), "EVTC"), "200 1 true")
	b.expect("old fight given to the guild", b.guildsOf(1), guildA)

	// The admin log is kept and converted, but belongs to no guild.
	var kept string
	b.db.QueryRow(ctx, "SELECT status || ' ' || fight_id FROM logs WHERE token_id = 1").Scan(&kept)
	b.expect("admin log kept", kept, "done 2")
	b.expect("admin log without guild", b.fightsOf(guildA), "1")
	b.expect("both are public", b.readable("", 2), "2 1")
}

// TestMigrationFromV2: two logs already assigned, converted again to read the
// represented guild; one represents another, and goes to the sender's only guild.
func TestMigrationFromV2(t *testing.T) {
	ctx, address, dir := context.Background(), emptyDatabase(t), t.TempDir()
	c, err := pgx.Connect(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	queries := []string{"CREATE TABLE migrations (version integer PRIMARY KEY, faite_le timestamptz NOT NULL DEFAULT now())", migrations[0], migrations[1],
		"INSERT INTO migrations (version) VALUES (1), (2)",
		"INSERT INTO comptes (gw2_id, nom, verifie_le, courriel, preuve, coffre) VALUES ('ID-1', 'Un.1111', now(), 'un@exemple.test', 'x', 'y')",
		"INSERT INTO compte_guildes VALUES (1, '" + guildA + "')",
		"INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le) VALUES ('mot_de_passe', 1, 'S', '{envoi,lecture,gestion}', '" + hashSecret("site") + "', now() + interval '20 days')",
		"INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le) VALUES ('appareil', 1, 'P', '{envoi}', '" + hashSecret("pc") + "', now() + interval '180 days')",
		"INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le) VALUES ('appareil', 1, 'Q', '{envoi}', '" + hashSecret("pc2") + "', now() + interval '3 days')"}
	os.MkdirAll(filepath.Join(dir, "logs"), 0o700)
	for i, represented := range []string{guildA, elsewhere} {
		n := fmt.Sprint(i + 1)
		os.WriteFile(filepath.Join(dir, "logs", n+".evtc"), []byte("EVTC"+dayFight(i+1, "Un.1111@"+represented)), 0o600)
		queries = append(queries, `INSERT INTO combats (boss_id, boss_nom, resultat, cm, cm_legendaire, echelle, debut, duree_ms, cibles, comptes, log_id)
			VALUES (7, 'Boss', 'down', true, false, 97, '2026-01-0`+n+` 20:00:00+00', 9000, '[]', 'Un.1111', `+n+`)`,
			"INSERT INTO logs (sha256, chemin, taille, jeton_id, etat, combat_id) VALUES ('"+strings.Repeat(n, 64)+"', 'logs/"+n+".evtc', 1, 2, 'termine', "+n+")",
			"INSERT INTO log_guildes VALUES ("+n+", '"+guildA+"')")
	}
	for _, query := range queries {
		if _, err := c.Exec(ctx, query); err != nil {
			t.Fatalf("%v : %.60s", err, query)
		}
	}
	b := mountAccounts(t, func(conf *Config) { conf.DatabaseURL, conf.DataDir = address, dir })
	_, v := b.call("GET", "/api/account", "site", nil)
	b.expect("verified account kept", fmt.Sprint(v["verified"], v["email"], v["vault"]), "trueun@exemple.testtrue")
	days := func(name string) (n float64) {
		b.db.QueryRow(ctx, "SELECT round(extract(epoch FROM expires_at - now()) / 86400)::float8 FROM tokens WHERE name = $1", name).Scan(&n)
		return
	}
	b.expect("end of access", fmt.Sprint(days("S"), days("P"), days("Q")), "20 30 3")
	b.expect("before the conversion", b.fightsOf(guildA), "")
	b.drain()
	b.expect("after the conversion", b.fightsOf(guildA), "2 1")
	_, v = b.call("GET", "/api/fights", b.token, nil)
	b.expect("no duplicate fight", v["total"], 2)
	b.expect("PC still paired", b.callStatus("GET", "/api/logs/1", "pc", nil), 200)
}

func TestProofs(t *testing.T) {
	p, ctx := newProofHasher(), context.Background()
	good, _ := decodeProof(proofOf("a"))
	other, _ := decodeProof(proofOf("b"))
	e, err := p.hashProof(ctx, good)
	e2, _ := p.hashProof(ctx, good)
	if err != nil || e == e2 {
		t.Error("salt not random")
	}
	for what, tc := range map[string]struct {
		proof []byte
		hash  string
		want  bool
	}{"good": {good, e, true}, "wrong": {other, e, false}, "unknown address": {good, "", false}} {
		if ok, err := p.check(ctx, tc.proof, tc.hash); ok != tc.want || err != nil {
			t.Errorf("%s : %v %v", what, ok, err)
		}
	}
	if _, err := p.check(ctx, good, "abc"); err == nil {
		t.Error("unreadable hash accepted")
	}
	// Slots taken: the abandoned request does not wait forever.
	for range concurrentHashes {
		p.places <- struct{}{}
	}
	short, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if _, err := p.check(short, good, e); err == nil {
		t.Error("computation started without a free slot")
	}
	for _, fake := range []string{"", "AAAA", proofOf("a") + "=", proofOf("a")[:42]} {
		if _, ok := decodeProof(fake); ok {
			t.Errorf("proof accepted: %q", fake)
		}
	}
}

// TestMigrationFromV4: key sessions end but keep their logs; the other tokens
// keep their rights, without the old "lecture" scope.
func TestMigrationFromV4(t *testing.T) {
	ctx, address := context.Background(), emptyDatabase(t)
	c, err := pgx.Connect(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	queries := append([]string{"CREATE TABLE migrations (version integer PRIMARY KEY, faite_le timestamptz NOT NULL DEFAULT now())"}, migrations[:4]...)
	queries = append(queries, "INSERT INTO migrations (version) VALUES (1), (2), (3), (4)",
		"INSERT INTO comptes (gw2_id, nom, verifie_le, courriel, preuve) VALUES ('ID-1', 'Un.1111', now(), 'un@exemple.test', 'x')",
		"INSERT INTO compte_guildes VALUES (1, '"+guildA+"')")
	for _, j := range []struct{ kind, scopes string }{{"cle", "lecture"}, {"mot_de_passe", "lecture,envoi,gestion"}, {"appareil", "envoi"}} {
		queries = append(queries, "INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le) VALUES ('"+j.kind+"', 1, 'J', '{"+j.scopes+"}', '"+hashSecret(j.kind)+"', now() + interval '1 day')")
	}
	queries = append(queries, "INSERT INTO logs (sha256, chemin, taille, jeton_id, etat) VALUES ('x', 'logs/x.evtc', 1, 1, 'echec')")
	for _, query := range queries {
		if _, err := c.Exec(ctx, query); err != nil {
			t.Fatalf("%v : %.60s", err, query)
		}
	}
	b := mountAccounts(t, func(conf *Config) { conf.DatabaseURL = address })
	b.expect("scopes", b.scan("SELECT string_agg(kind || array_to_string(scopes, ',', '') || (revoked_at IS NOT NULL), ' ' ORDER BY id) FROM tokens WHERE account_id = 1"),
		"api_keytrue passwordupload,managefalse deviceuploadfalse")
	b.expect("log kept", b.scan("SELECT token_id::text FROM logs"), "1")
	for route, wanted := range map[string][3]string{ // key, password, device
		"GET /api/fights":    {"200", "200", "200"},
		"GET /api/account":   {"401 invalid_token", "200", "403 insufficient_scope"},
		"GET /api/tokens":    {"401 invalid_token", "200", "403 insufficient_scope"},
		"GET /api/vault":     {"401 invalid_token", "404 vault_empty", "403 insufficient_scope"},
		"POST /api/pairings": {"401 invalid_token", "201", "403 insufficient_scope"},
		"POST /api/logs":     {"401 invalid_token", "422 invalid_log", "422 invalid_log"},
	} {
		m, path, _ := strings.Cut(route, " ")
		for i, token := range []string{"cle", "mot_de_passe", "appareil"} {
			code, v := b.call(m, path, token, nil)
			got := fmt.Sprint(code)
			if code >= 400 && v["code"] != nil {
				got += fmt.Sprint(" ", v["code"])
			}
			b.expect(route+" "+token, got, wanted[i])
		}
	}
}

// TestMigrationFromV6: the values exposed by the API become English, and nobody
// loses an access nor a pending link. The old rows are written with the old names.
func TestMigrationFromV6(t *testing.T) {
	ctx, address := context.Background(), emptyDatabase(t)
	c, err := pgx.Connect(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	queries := append([]string{"CREATE TABLE migrations (version integer PRIMARY KEY, faite_le timestamptz NOT NULL DEFAULT now())"}, migrations[:6]...)
	queries = append(queries, "INSERT INTO migrations (version) SELECT generate_series(1, 6)",
		"INSERT INTO comptes (gw2_id, nom, verifie_le, courriel, preuve) VALUES ('ID-1', 'Un.1111', now(), 'un@exemple.test', 'x')",
		"INSERT INTO comptes (gw2_id, nom, verifie_le) VALUES ('ID-2', 'Deux.2222', now())",
		"INSERT INTO compte_guildes VALUES (1, '"+guildA+"')",
		"INSERT INTO liens VALUES (1, '"+hashSecret("reset")+"', 'reinitialisation', 'un@exemple.test', now() + interval '1 hour')",
		"INSERT INTO liens VALUES (2, '"+hashSecret("signup")+"', 'creation', 'deux@exemple.test', now() + interval '1 hour')",
		"INSERT INTO jetons (genre, nom, portees, empreinte, revoque_le) VALUES ('admin', 'A', '{envoi}', 'a', now())")
	for _, j := range []struct{ kind, scopes, revoked string }{{"cle", "", "now()"}, {"mot_de_passe", "envoi,gestion", "NULL"}, {"appareil", "envoi", "NULL"}, {"appareil", "envoi", "now()"}} {
		queries = append(queries, "INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le, revoque_le) VALUES ('"+j.kind+"', 1, 'J', '{"+j.scopes+"}', '"+
			hashSecret(j.kind+j.revoked)+"', now() + interval '1 day', "+j.revoked+")")
	}
	for _, query := range queries {
		if _, err := c.Exec(ctx, query); err != nil {
			t.Fatalf("%v : %.60s", err, query)
		}
	}
	b := mountAccounts(t, func(conf *Config) { conf.DatabaseURL = address })
	b.expect("tokens", b.scan("SELECT string_agg(concat_ws(' ', kind, scopes::text, revoked_at IS NOT NULL), ', ' ORDER BY id) FROM tokens WHERE name IN ('A', 'J')"),
		"admin {upload} t, api_key {} t, password {upload,manage} f, device {upload} f, device {upload} t")
	b.expect("links", b.scan("SELECT string_agg(purpose, ' ' ORDER BY account_id) FROM email_links"), "password_reset signup")
	b.expect("migrated once", b.scan("SELECT max(version)::text FROM migrations"), fmt.Sprint(len(migrations)))

	const site, pc = "mot_de_passeNULL", "appareilNULL"
	_, v := b.call("GET", "/api/account", site, nil)
	b.expect("session kept", fmt.Sprint(v["account_name"], v["login_method"]), "Un.1111password")
	b.expect("device kept", b.callStatus("POST", "/api/logs", pc, nil), "422 invalid_log")
	b.expect("device still limited", b.callStatus("GET", "/api/account", pc, nil), "403 insufficient_scope")
	b.expect("revoked device", b.callStatus("POST", "/api/logs", "appareilnow()", nil), "401 invalid_token")
	_, v = b.post("/api/email-links/preview", "", map[string]string{"token": "reset"})
	b.expect("preview", v["purpose"], "password_reset")
	for link, name := range map[string]string{"signup": "Deux.2222", "reset": "Un.1111"} {
		code, v := b.post("/api/email-links/confirm", "", map[string]string{"token": link, "password_proof": proofOf("mdp")})
		b.expect("link "+link, fmt.Sprint(code, v["account_name"]), "201"+name)
	}

	// The constraints are back, with the new values only.
	for _, query := range []string{"UPDATE tokens SET kind = 'appareil' WHERE kind = 'device'", "INSERT INTO email_links VALUES (1, 'z', 'creation', 'x', now())"} {
		if _, err := c.Exec(ctx, query); err == nil || !strings.Contains(err.Error(), "_check") {
			t.Errorf("old value accepted: %v, %s", err, query)
		}
	}
}

// TestMigrationFromV7: logs in every state, and fights with several targets, one or none.
func TestMigrationFromV7(t *testing.T) {
	ctx, address, dir := context.Background(), emptyDatabase(t), t.TempDir()
	c, err := pgx.Connect(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	for _, d := range []string{"logs", "json"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// Elite Insights file kept since an older version: the details are computed from it on each request.
	if err := writeGzip(filepath.Join(dir, "json", "old.json.gz"), []byte(dayFight(3, "Un.1111", "x.1"))); err != nil {
		t.Fatal(err)
	}
	queries := append([]string{"CREATE TABLE migrations (version integer PRIMARY KEY, faite_le timestamptz NOT NULL DEFAULT now())"}, migrations[:7]...)
	queries = append(queries, "INSERT INTO migrations (version) SELECT generate_series(1, 7)",
		"INSERT INTO comptes (gw2_id, nom, verifie_le, courriel, preuve) VALUES ('ID-1', 'Un.1111', now(), 'un@exemple.test', 'x')",
		"INSERT INTO compte_guildes VALUES (1, '"+guildA+"')",
		"INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le) VALUES ('password', 1, 'S', '{upload,manage}', '"+hashSecret("site")+"', now() + interval '1 day')")
	for i, targets := range []string{`[{"id": 7, "nom": "Boss « A »", "vie_restante": 40.5}, {"id": 8, "nom": "B", "vie_restante": 0}]`, `[{"id": 7, "nom": "Boss", "vie_restante": 12.34}]`, "[]"} {
		queries = append(queries, fmt.Sprintf(`INSERT INTO combats (boss_id, boss_nom, resultat, cm, cm_legendaire, echelle, debut, duree_ms, cibles, comptes, log_id)
			VALUES (7, 'Boss', 'try', true, false, 97, '2026-01-1%d 20:00:00+00', 9000, '%s', 'Un.1111', %d)`, i, targets, i+3))
	}
	for i, l := range []string{ // state, attempts, end of lease, error, fight, Elite Insights file
		"'en_attente', 0, NULL, '', NULL, NULL",
		"'en_cours', 1, now() - interval '1 minute', '', NULL, NULL",
		"'termine', 1, NULL, '', 1, 'json/old.json.gz'",
		"'termine', 1, NULL, '', 2, NULL",
		"'termine', 1, NULL, '', 3, NULL",
		"'echec', 3, NULL, 'ancienne phrase', NULL, NULL",
		"'en_cours', 1, now() + interval '1 hour', '', NULL, NULL",
	} {
		n := fmt.Sprint(i + 1)
		if err := os.WriteFile(filepath.Join(dir, "logs", n+".evtc"), []byte("EVTC"+dayFight(i+1, "Un.1111")), 0o600); err != nil {
			t.Fatal(err)
		}
		queries = append(queries, "INSERT INTO logs (sha256, chemin, taille, jeton_id, etat, essais, bail_fin, erreur, combat_id, chemin_json) VALUES ('"+strings.Repeat(n, 64)+"', 'logs/"+n+".evtc', 1, 1, "+l+")",
			"INSERT INTO envois VALUES ("+n+", 1, 'Un.1111', '{"+guildA+"}', '"+guildA+"')")
	}
	for _, query := range queries {
		if _, err := c.Exec(ctx, query); err != nil {
			t.Fatalf("%v : %.60s", err, query)
		}
	}
	b := mountAccounts(t, func(conf *Config) { conf.DatabaseURL, conf.DataDir = address, dir })
	states := func() string {
		s := []string{}
		for i := range 7 {
			_, v := b.call("GET", fmt.Sprint("/api/logs/", i+1), "site", nil)
			s = append(s, fmt.Sprint(v["status"], v["attempts"]))
		}
		return strings.Join(s, " ")
	}
	b.expect("states", states(), "pending0 processing1 done1 done1 done1 failed3 processing1")
	_, v := b.call("GET", "/api/logs/6", "site", nil)
	b.expect("old error text kept", v["error"], "ancienne phrase")
	_, v = b.call("GET", "/api/logs/3", "site", nil)
	b.expect("fight of a log", v["fight_id"], 1)
	for id, wanted := range map[int]string{
		1: "[map[health_left:40.5 id:7 name:Boss « A »] map[health_left:0 id:8 name:B]]",
		2: "[map[health_left:12.34 id:7 name:Boss]]",
		3: "[]",
	} {
		_, v := b.call("GET", fmt.Sprint("/api/fights/", id), "site", nil)
		b.expect(fmt.Sprint("targets of fight ", id), v["targets"], wanted)
	}
	code, v := b.call("GET", "/api/fights/1/details", "site", nil)
	b.expect("details of an old fight", fmt.Sprint(code, v["duration_ms"], len(v["players"].([]any))), "200 9000 2")

	// The waiting log and the one whose lease has expired are converted; the live lease is respected.
	b.drain()
	b.expect("states after conversion", states(), "done1 done2 done1 done1 done1 failed3 processing1")

	b.expect("default state", b.scan("INSERT INTO logs (sha256, path, size_bytes, token_id) VALUES ('x', 'x', 1, 1) RETURNING status"), "pending")
	b.expect("index", b.scan("SELECT (indexdef LIKE '%pending%processing%')::text FROM pg_indexes WHERE indexname = 'logs_queue'"), "true")
	for _, old := range []string{"en_attente", "en_cours", "termine", "echec"} {
		if _, err := c.Exec(ctx, "UPDATE logs SET status = $1 WHERE id = 1", old); err == nil || !strings.Contains(err.Error(), "logs_status_check") {
			t.Errorf("old value accepted: %v, %s", err, old)
		}
	}
}

// TestMigrationFromV8: every name of the database becomes English. All the tables hold
// data, which stays as it is, and a new database ends up with the very same schema.
// requestIn asks for an account from a page in the given language.
func (b *accountBench) requestIn(language, id, name, email string) string {
	b.Helper()
	challenge, fin := b.challenge()
	return b.callStatus("POST", "/api/email-links", "", map[string]string{"email": email, "language": language,
		"challenge": challenge, "subtoken": b.subtoken(challenge, fin, id, name, guildList([]string{guildA}), nil)})
}

func TestMailLanguage(t *testing.T) {
	b := mountAccounts(t, nil)
	b.internalAPI().emailLimit.number = 100
	b.internalAPI().accountEmailLimit.number = 100
	languageOf := func(name string) string {
		b.Helper()
		return b.scan("SELECT language FROM accounts WHERE name = $1", name)
	}
	mail := func(email, subject string, fragments ...string) string {
		b.Helper()
		got, body, link := b.lastMail(email)
		b.expect("subject", got, subject)
		for _, f := range fragments {
			if !strings.Contains(body, f) {
				b.Errorf("%q missing in: %s", f, body)
			}
		}
		return link
	}
	reset := func(email string) {
		b.Helper()
		code, _ := b.post("/api/password-resets", "", map[string]string{"email": email})
		b.expect("reset", code, 202)
	}

	b.expect("unknown language", b.requestIn("de", "id-1", "Un.1111", "un@exemple.test"), "400 bad_request")
	b.expect("nothing recorded", b.scan("SELECT count(*)::text FROM accounts WHERE id <> $1", b.account), "0")

	// The three mails in English, from the English page.
	b.expect("request", b.requestIn("en", "id-1", "Un.1111", "un@exemple.test"), "202")
	link := mail("un@exemple.test", "Confirm your email address", "Guild Wars 2 account Un.1111", "https://site.example/en/account/#link=", "no need to reply")
	code, v := b.post("/api/email-links/confirm", "", map[string]string{"token": link, "password_proof": proofOf("mdp")})
	b.expect("confirmation", code, 201)
	session := fmt.Sprint(v["token"])
	b.expect("language of the account", languageOf("Un.1111"), "en")

	// Asked for from the French page: the address keeps the language of its account.
	b.expect("request", b.requestIn("fr", "id-2", "Deux.2222", "un@exemple.test"), "202")
	mail("un@exemple.test", "You already have an account", "https://site.example/en/account/\r\n", "no need to reply")
	b.expect("language of the requester", languageOf("Deux.2222"), "fr")
	reset("un@exemple.test")
	mail("un@exemple.test", "Choose a new password", "(Guild Wars 2 account Un.1111)", "https://site.example/en/account/#link=")

	// Changed in the profile.
	change := func(token, language string) string {
		b.Helper()
		return b.callStatus("PUT", "/api/account/language", token, map[string]string{"language": language})
	}
	profile := func() any {
		b.Helper()
		_, v := b.call("GET", "/api/account", session, nil)
		return v["language"]
	}
	b.expect("in the profile", profile(), "en")
	b.expect("unknown language refused", change(session, "de")+" "+change(session, ""), "400 bad_request 400 bad_request")
	b.expect("without session", change("", "fr"), "401 invalid_token")
	b.expect("unchanged", languageOf("Un.1111"), "en")
	b.expect("change", change(session, "fr"), "200")
	b.expect("in the profile", profile(), "fr")

	// The three mails in French. An account without a chosen language is French.
	reset("un@exemple.test")
	mail("un@exemple.test", "Choisissez un nouveau mot de passe", "(compte Guild Wars 2 Un.1111)", "https://site.example/compte/#lien=", "inutile d'y répondre")
	b.expect("request", b.requestIn("en", "id-3", "Trois.3333", "un@exemple.test"), "202")
	mail("un@exemple.test", "Vous avez déjà un compte", "https://site.example/compte/\r\n")
	code, _ = b.request("id-4", "Quatre.4444", "quatre@exemple.test", guildA)
	b.expect("request without language", code, 202)
	mail("quatre@exemple.test", "Confirmez votre adresse mail", "https://site.example/compte/#lien=")
}

func TestMigrationFromV8(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	open := func(address string) *pgx.Conn {
		c, err := pgx.Connect(ctx, address)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close(ctx) })
		return c
	}
	text := func(c *pgx.Conn, query string) (s string) {
		t.Helper()
		if err := c.QueryRow(ctx, query).Scan(&s); err != nil {
			t.Fatalf("%v : %.80s", err, query)
		}
		return
	}
	start := func(address string) {
		t.Helper()
		db, err := openDatabase(ctx, address, dir)
		if err != nil {
			t.Fatal(err)
		}
		db.Close()
	}

	old := emptyDatabase(t)
	c := open(old)
	queries := append([]string{"CREATE TABLE migrations (version integer PRIMARY KEY, faite_le timestamptz NOT NULL DEFAULT now())"}, migrations[:8]...)
	queries = append(queries, "INSERT INTO migrations (version) SELECT generate_series(1, 8)",
		`INSERT INTO comptes (gw2_id, nom, verifie_le, courriel, preuve, coffre, initial_password) VALUES
			('ID-1', 'Un.1111', now(), 'un@exemple.test', 'x', 'y', false), ('ID-2', NULL, now() - interval '40 days', NULL, NULL, NULL, false),
			('ID-3', 'Trois.3333', now(), 'trois@exemple.test', 'z', NULL, true)`,
		`INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le, vu_le, revoque_le) VALUES
			('admin', NULL, 'A', '{}', 'a', NULL, NULL, now()), ('password', 1, 'S', '{upload,manage}', 'b', now() + interval '1 day', now(), NULL),
			('device', 1, 'P', '{upload}', 'c', now() + interval '30 days', NULL, NULL), ('api_key', 2, 'K', '{}', 'd', now(), now(), now())`,
		"INSERT INTO defis (empreinte, expire_le) VALUES ('e', now() + interval '5 minutes')",
		"INSERT INTO codes VALUES ('f', 2, now() + interval '1 minute')",
		`INSERT INTO combats (boss_id, boss_nom, resultat, cm, cm_legendaire, echelle, debut, duree_ms, vie_restante, cibles, comptes, log_id) VALUES
			(7, 'Boss « A »', 'down', true, false, 97, '2026-01-01 20:00:00+00', 9000, NULL, '[]', 'Un.1111', 1),
			(8, 'B', 'try', false, true, 0, '2026-01-02 20:00:00+00', 8000, 40.5, '[{"id": 8, "name": "B", "health_left": 40.5}]', 'Trois.3333 Un.1111', 2)`,
		`INSERT INTO joueurs (combat_id, compte, personnage, specialisation, groupe) VALUES
			(1, 'Un.1111', 'Élan', 'Herald', 1), (2, 'Un.1111', 'Élan', 'Herald', 2), (2, 'Trois.3333', 'T', 'Scourge', 1)`,
		`INSERT INTO logs (sha256, chemin, chemin_json, taille, jeton_id, etat, essais, bail, bail_fin, erreur, version_ei, combat_id, portees) VALUES
			('1', 'logs/1.zevtc', 'json/1.json.gz', 11, 2, 'done', 1, NULL, NULL, '', '3.7', 1, '{"Un.1111": "G"}'),
			('2', 'logs/2.zevtc', 'json/2.json.gz', 12, 3, 'done', 2, NULL, NULL, '', '3.7', 2, '{}'),
			('3', 'logs/3.zevtc', NULL, 13, 3, 'processing', 1, 'host', now() + interval '1 hour', '', '', NULL, NULL),
			('4', 'logs/4.zevtc', NULL, 14, 1, 'failed', 3, NULL, NULL, 'ancienne phrase', '', NULL, NULL),
			('5', 'logs/5.zevtc', NULL, 15, 3, 'pending', 0, NULL, NULL, '', '', NULL, NULL)`,
		"INSERT INTO compte_guildes VALUES (1, 'G'), (1, 'H'), (3, 'G')",
		"INSERT INTO liens VALUES (1, 'g', 'password_reset', 'un@exemple.test', now() + interval '1 hour'), (2, 'h', 'signup', 'deux@exemple.test', now())",
		"INSERT INTO envois VALUES (1, 1, 'Un.1111', '{G,H}', 'G'), (2, 3, NULL, '{G}', NULL), (5, 1, 'Un.1111', '{}', NULL)")
	for _, query := range queries {
		if _, err := c.Exec(ctx, query); err != nil {
			t.Fatalf("%v : %.60s", err, query)
		}
	}

	// A row written as text has the values of all its columns, without their names.
	// The file of a table changes if PostgreSQL copies it.
	const listTables = "SELECT string_agg(relname, ' ' ORDER BY relname) FROM pg_class WHERE relkind = 'r' AND relnamespace = 'public'::regnamespace"
	renamed := map[string]string{"comptes": "accounts", "jetons": "tokens", "defis": "challenges", "codes": "pairing_codes", "combats": "fights", "joueurs": "players",
		"compte_guildes": "account_guilds", "liens": "email_links", "envois": "uploads", "logs": "logs", "migrations": "migrations"}
	content := func(table, condition string) string {
		return text(c, "SELECT pg_relation_filenode('"+table+"') || E'\\n' || coalesce(string_agg(r::text, E'\\n' ORDER BY r::text), '') FROM "+table+" r"+condition)
	}
	sequence := func(table string) string {
		return text(c, "SELECT coalesce((SELECT last_value::text FROM pg_sequences WHERE sequencename = '"+table+"_id_seq'), 'none')")
	}
	oldTables := strings.Fields(text(c, listTables))
	if len(oldTables) != len(renamed) {
		t.Errorf("tables: %v", oldTables)
	}
	before, sequences := map[string]string{}, map[string]string{}
	for _, table := range oldTables {
		before[table], sequences[table] = content(table, ""), sequence(table)
		if !strings.Contains(before[table], "\n(") {
			t.Errorf("table without data: %s", table)
		}
	}
	const catalogue = `SELECT string_agg(name, ' ' ORDER BY name) FROM (
		SELECT relname::text AS name FROM pg_class WHERE relnamespace = 'public'::regnamespace
		UNION SELECT attname FROM pg_attribute a JOIN pg_class c ON c.oid = attrelid WHERE relnamespace = 'public'::regnamespace AND relkind <> 'S' AND attnum > 0 AND NOT attisdropped
		UNION SELECT conname FROM pg_constraint WHERE connamespace = 'public'::regnamespace
		UNION SELECT typname FROM pg_type WHERE typnamespace = 'public'::regnamespace
		UNION SELECT proname FROM pg_proc WHERE pronamespace = 'public'::regnamespace
		UNION SELECT tgname FROM pg_trigger t JOIN pg_class c ON c.oid = tgrelid WHERE relnamespace = 'public'::regnamespace AND NOT tgisinternal)`
	oldNames := text(c, catalogue)

	start(old)
	if got := text(c, "SELECT string_agg(language, ' ') FROM accounts"); got != "fr fr fr" {
		t.Errorf("language of the old accounts: %s", got)
	}
	for _, table := range oldTables {
		condition := ""
		if table == "migrations" {
			condition = " WHERE version <= 8"
		}
		after := content(renamed[table], condition)
		if table == "comptes" { // without the column added by a later migration, checked above
			after = strings.ReplaceAll(after, ",fr)", ")")
		}
		if after != before[table] {
			t.Errorf("%s changed:\n%s\n%s", table, before[table], after)
		}
		if after := sequence(renamed[table]); after != sequences[table] {
			t.Errorf("sequence of %s: %s, then %s", table, sequences[table], after)
		}
	}

	// No old word is left, except the ones that are the same in English.
	same := " account boss check cm codes ei fkey gw2 id initial json key log logs migrations ms not null password pkey seq sha256 version "
	oldWords := " " + strings.ReplaceAll(oldNames, "_", " ") + " "
	for _, name := range strings.Fields(text(c, catalogue)) {
		for _, word := range strings.Split(name, "_") {
			if word != "" && !strings.Contains(same, " "+word+" ") && strings.Contains(oldWords, " "+word+" ") {
				t.Errorf("old word %q left in %s", word, name)
			}
		}
	}

	// Columns in their order, constraints, indexes and sequences, with their names.
	const schema = `SELECT string_agg(line, E'\n' ORDER BY line) FROM (
		SELECT concat_ws(' ', 'column', c.relname, attnum, attname, format_type(atttypid, atttypmod), attnotnull, attidentity, pg_get_expr(adbin, adrelid)) AS line
			FROM pg_attribute a JOIN pg_class c ON c.oid = attrelid LEFT JOIN pg_attrdef ON adrelid = attrelid AND adnum = attnum
			WHERE relnamespace = 'public'::regnamespace AND relkind = 'r' AND attnum > 0 AND NOT attisdropped
		UNION ALL SELECT concat_ws(' ', 'constraint', conrelid::regclass, conname, contype, pg_get_constraintdef(oid)) FROM pg_constraint WHERE connamespace = 'public'::regnamespace
		UNION ALL SELECT concat_ws(' ', 'index', indexdef) FROM pg_indexes WHERE schemaname = 'public'
		UNION ALL SELECT concat_ws(' ', 'sequence', s.relname, d.refobjid::regclass, d.refobjsubid) FROM pg_class s
			JOIN pg_depend d ON d.objid = s.oid AND d.deptype = 'i' WHERE s.relkind = 'S' AND s.relnamespace = 'public'::regnamespace)`
	migrated := text(c, schema)
	recent := emptyDatabase(t)
	start(recent)
	n := open(recent)
	if created := text(n, schema); created != migrated {
		t.Errorf("schemas differ, new database:\n%s\nmigrated database:\n%s", created, migrated)
	}

	// Both start again without any change.
	for address, c := range map[string]*pgx.Conn{old: c, recent: n} {
		versions := text(c, "SELECT string_agg(r::text, ' ' ORDER BY version) FROM migrations r")
		start(address)
		if text(c, schema) != migrated || text(c, "SELECT string_agg(r::text, ' ' ORDER BY version) FROM migrations r") != versions {
			t.Error("a restart changed the database")
		}
	}
}
