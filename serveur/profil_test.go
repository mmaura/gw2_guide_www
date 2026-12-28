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

// fauxSMTP garde les mails reçus. Il exige STARTTLS et un mot de passe.
type fauxSMTP struct {
	sync.Mutex
	certificat tls.Certificate
	sansTLS    bool // ne propose pas STARTTLS
	refus      bool // refuse chaque destinataire, en citant son adresse
	mails      map[string][]string
}

func nouveauFauxSMTP(t *testing.T) (*fauxSMTP, SMTPConfig) {
	t.Helper()
	// Certificat de test de httptest, valable pour 127.0.0.1.
	h := httptest.NewTLSServer(nil)
	defer h.Close()
	racines := x509.NewCertPool()
	racines.AddCert(h.Certificate())
	f := &fauxSMTP{certificat: h.TLS.Certificates[0], mails: map[string][]string{}}
	ecoute, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ecoute.Close() })
	go func() {
		for {
			c, err := ecoute.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f, SMTPConfig{Site: "https://site.example", Hote: "127.0.0.1", Port: ecoute.Addr().(*net.TCPAddr).Port,
		Utilisateur: "robot", MDP: "secret-smtp", Expediteur: &mail.Address{Name: "Portail", Address: "robot@site.example"}, racines: racines}
}

func (f *fauxSMTP) serve(c net.Conn) {
	defer func() { c.Close() }()
	l := bufio.NewReader(c)
	dire := func(s string) { io.WriteString(c, s+"\r\n") }
	dire("220 bonjour")
	chiffre, identifie, destinataire := false, false, ""
	for {
		row, err := l.ReadString('\n')
		if err != nil {
			return
		}
		row = strings.TrimSpace(row)
		f.Lock()
		sansTLS, refus := f.sansTLS, f.refus
		f.Unlock()
		switch mot, _, _ := strings.Cut(strings.ToUpper(row), " "); {
		case mot == "EHLO" && !chiffre && !sansTLS:
			dire("250-ici\r\n250 STARTTLS")
		case mot == "EHLO":
			dire("250-ici\r\n250 AUTH PLAIN")
		case mot == "STARTTLS" && !sansTLS:
			dire("220 allez")
			c = tls.Server(c, &tls.Config{Certificates: []tls.Certificate{f.certificat}})
			l, chiffre = bufio.NewReader(c), true
		case mot == "AUTH" && chiffre:
			identifie = strings.HasSuffix(row, base64.StdEncoding.EncodeToString([]byte("\x00robot\x00secret-smtp")))
			dire("235 ok")
		case mot == "MAIL" && identifie:
			dire("250 ok")
		case mot == "RCPT" && refus:
			dire("550 " + row + " inconnu")
		case mot == "RCPT" && identifie:
			destinataire = strings.Trim(row[len("RCPT TO:"):], "<>")
			dire("250 ok")
		case mot == "DATA":
			dire("354 allez")
			var texte strings.Builder
			for {
				row, err := l.ReadString('\n')
				if err != nil {
					return
				}
				if row == ".\r\n" {
					break
				}
				texte.WriteString(strings.TrimPrefix(row, "."))
			}
			f.Lock()
			f.mails[destinataire] = append(f.mails[destinataire], texte.String())
			f.Unlock()
			dire("250 ok")
		case mot == "QUIT":
			dire("221 adieu")
			return
		default:
			dire("502 non")
		}
	}
}

func (f *fauxSMTP) nombre(courriel string) int {
	f.Lock()
	defer f.Unlock()
	return len(f.mails[courriel])
}

// dernier rend le sujet, le texte et le lien du dernier mail reçu.
func (b *bancComptes) dernier(courriel string) (sujet, texte, lien string) {
	b.Helper()
	b.interne().mailer.Wait()
	b.smtp.Lock()
	defer b.smtp.Unlock()
	l := b.smtp.mails[courriel]
	if len(l) == 0 {
		b.Fatal("aucun mail reçu")
	}
	m, err := mail.ReadMessage(strings.NewReader(l[len(l)-1]))
	if err != nil {
		b.Fatal(err)
	}
	corps, _ := io.ReadAll(quotedprintable.NewReader(m.Body))
	sujet, _ = new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
	if t := regexp.MustCompile(`https://site\.example/compte/#lien=(\S+)`).FindSubmatch(corps); t != nil {
		lien = string(t[1])
	}
	return sujet, string(corps), lien
}

// preuveDe remplace le calcul du navigateur : le serveur n'en voit que 32 octets.
func preuveDe(mdp string) string {
	h := sha256.Sum256([]byte(mdp))
	return base64url.EncodeToString(h[:])
}

func (b *bancComptes) demander(methode, chemin, jeton string, corps any) string {
	b.Helper()
	j, _ := json.Marshal(corps)
	code, v := b.appel(methode, chemin, jeton, j)
	if v["code"] == nil {
		return fmt.Sprint(code)
	}
	return fmt.Sprintf("%d %s", code, v["code"])
}

// joueur ouvre un compte vérifié par le vrai parcours et rend sa session par
// mot de passe. Celui-ci est « mdp ».
func (b *bancComptes) joueur(id, nom, courriel string) string {
	b.Helper()
	code, _ := b.request(id, nom, courriel, strings.ToLower(guilde))
	b.attendu("demande de compte", code, 202)
	_, _, lien := b.dernier(courriel)
	code, v := b.poster("/api/email-links/confirm", "", map[string]string{"token": lien, "password_proof": preuveDe("mdp")})
	b.attendu("confirmation", code, 201)
	b.sites[id] = fmt.Sprint(v["token"])
	return b.sites[id]
}

func (b *bancComptes) signIn(courriel, mdp string) (int, map[string]any) {
	b.Helper()
	return b.poster("/api/sessions", "", map[string]string{"email": courriel, "password_proof": preuveDe(mdp)})
}

const coffreA = "v1.AAAAAAAAAAAAAAAA.AAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func TestCompteVerifie(t *testing.T) {
	b := monterComptes(t, nil)
	for _, faux := range []string{"", "a", "a@b", "é@exemple.test", "a@exemple.test\r\nBcc: c@exemple.test", "a b@exemple.test", "<a@exemple.test>", strings.Repeat("a", 250) + "@exemple.test"} {
		code, v := b.request("id-1", "Un.1111", faux, guilde)
		b.attendu("adresse "+faux, fmt.Sprint(code, v["code"]), "400invalid_email")
	}
	b.attendu("adresse refusée : rien d'enregistré", b.scan("SELECT count(*)::text FROM accounts WHERE id <> $1", b.account), "0")
	code, v := b.request("id-1", "Un.1111", "  Un@Exemple.TEST ", guilde)
	b.attendu("demande", fmt.Sprint(code, v), "202 map[requested:true]")
	account := b.scan("SELECT id::text FROM accounts WHERE name = 'Un.1111'")
	sujet, texte, lien := b.dernier("un@exemple.test")
	b.attendu("sujet", sujet, "Confirmez votre adresse mail")
	b.attendu("mail", strings.Contains(texte, "Un.1111") && strings.Contains(texte, "24 heures"), true)

	for range 2 {
		code, v := b.poster("/api/email-links/preview", "", map[string]string{"token": lien})
		b.attendu("aperçu", fmt.Sprint(code, v["email"], v["account_name"], v["purpose"]), "200un@exemple.testUn.1111signup")
	}
	b.attendu("preuve illisible", b.demander("POST", "/api/email-links/confirm", "", map[string]string{"token": lien, "password_proof": "court"}), "400 bad_request")
	code, v = b.poster("/api/email-links/confirm", "", map[string]string{"token": lien, "password_proof": preuveDe("mdp")})
	b.attendu("confirmation", fmt.Sprint(code, v["account_name"], v["account_id"], v["verified"], v["scopes"]), "201Un.1111"+account+"true [upload manage]")
	if _, texte := v["account_id"].(string); !texte {
		t.Error("account_id must be a string")
	}
	site := fmt.Sprint(v["token"])
	b.attendu("lien réutilisé", b.demander("POST", "/api/email-links/confirm", "", map[string]string{"token": lien, "password_proof": preuveDe("mdp")}), "403 invalid_link")
	b.attendu("aperçu après usage", b.demander("POST", "/api/email-links/preview", "", map[string]string{"token": lien}), "403 invalid_link")

	// Verified account: refused whatever its guilds, and nothing changes.
	pc := b.createPairingCode(site, "PC")
	for _, g := range []string{guilde, "autre"} {
		code, v = b.request("id-1", "Neuf.1111", "neuf@exemple.test", g)
		b.attendu("déjà vérifié", fmt.Sprint(code, v["code"]), "409already_verified")
	}
	b.attendu("appareil intact", b.demander("POST", "/api/logs", pc, nil), "422 invalid_log")
	b.attendu("aucun mail", b.smtp.nombre("neuf@exemple.test"), 0)
	w := httptest.NewRecorder()
	b.api.ServeHTTP(w, httptest.NewRequest("POST", "/api/connexions", strings.NewReader("{}")))
	b.attendu("connexion par clé retirée", w.Code, 404)

	_, v = b.appel("GET", "/api/account", site, nil)
	b.attendu("profil", fmt.Sprint(v["account_id"], v["account_name"], v["verified"], v["email"], v["vault"], v["login_method"], v["guild_count"]), account+"Un.1111trueun@exemple.testfalsepassword1")
	fin, _ := time.Parse(time.RFC3339, fmt.Sprint(v["membership_expires_at"]))
	b.attendu("fin de la preuve", time.Until(fin).Round(time.Hour), membershipDuration)

	// Connexion par mot de passe.
	code, v = b.signIn(" UN@exemple.test", "mdp")
	b.attendu("connexion", fmt.Sprint(code, v["verified"], v["account_id"], v["scopes"]), "201 true"+account+"[upload manage]")
	code, connu := b.signIn("un@exemple.test", "faux")
	code2, inconnu := b.signIn("personne@exemple.test", "faux")
	b.attendu("réponse, adresse connue ou non", fmt.Sprint(code, connu), fmt.Sprint(code2, inconnu))
	b.attendu("refus", fmt.Sprint(code, connu["code"]), "403invalid_credentials")

	// Coffre.
	b.attendu("coffre vide", b.demander("GET", "/api/vault", site, nil), "404 vault_empty")
	b.attendu("coffre en clair", b.demander("PUT", "/api/vault", site, map[string]string{"vault": "AAAAAAAA-AAAA"}), "400 bad_request")
	b.attendu("coffre rangé", b.demander("PUT", "/api/vault", site, map[string]string{"vault": coffreA}), 200)
	_, v = b.appel("GET", "/api/vault", site, nil)
	b.attendu("coffre relu", v["vault"], coffreA)
	_, v = b.appel("GET", "/api/account", site, nil)
	b.attendu("coffre au profil", v["vault"], true)
	b.attendu("coffre effacé", b.demander("DELETE", "/api/vault", site, nil), 200)
	b.attendu("coffre parti", b.demander("GET", "/api/vault", site, nil), "404 vault_empty")

	// Rien de secret, ni dans le journal, ni en clair dans la base.
	s := b.journal.String()
	for _, secret := range []string{"exemple.test", "1111", lien, preuveDe("mdp"), coffreA, "gw2h_", "secret-smtp"} {
		if strings.Contains(s, secret) {
			t.Errorf("donnée sensible dans le journal : %s", secret)
		}
	}
	var n int
	b.base.QueryRow(context.Background(), "SELECT count(*) FROM accounts WHERE password_hash LIKE '19456$2$1$%' AND password_hash NOT LIKE '%' || $1 || '%'", preuveDe("mdp")).Scan(&n)
	b.attendu("empreinte Argon2id", n, 1)
}

// Any player with a verified account signs up, pairs a PC and uploads fights
// that everybody reads: without a guild, or with one this server never saw.
func TestAnyPlayer(t *testing.T) {
	for name, guilds := range map[string][]string{"no guild": nil, "any guild": {ailleurs}} {
		t.Run(name, func(t *testing.T) {
			b := monterComptes(t, nil)
			const email = "un@exemple.test"
			code, _ := b.request("id-1", "Un.1111", email, guilds...)
			b.attendu("request", code, 202)
			_, _, link := b.dernier(email)
			code, v := b.poster("/api/email-links/confirm", "", map[string]string{"token": link, "password_proof": preuveDe("mdp")})
			b.attendu("created", code, 201)
			site := fmt.Sprint(v["token"])
			_, v = b.appel("GET", "/api/account", site, nil)
			b.attendu("guild count", v["guild_count"], len(guilds))

			b.envoi(b.createPairingCode(site, "PC"), jour(1, "Un.1111@"+ailleurs), "202 1 false")
			b.envoi(site, jour(2, "Un.1111"), "202 2 false")
			b.vider()
			b.attendu("fights, for a visitor", b.readable("", 3), "2 1")
			label := strings.Join(guilds, "") // represented without being a member: no label
			b.attendu("labels", b.guildsOf(1)+" "+b.guildsOf(2), label+" "+label)
			b.attendu("nothing to assign", b.aClasser(site), "0:")
			b.attendu("foreign guild", b.demander("POST", "/api/assignments", site, map[string]any{"logs": []int{1}, "guild_id": guildeC}), "409 not_assignable")
		})
	}
}

func TestLiens(t *testing.T) {
	b := monterComptes(t, nil)
	b.interne().emailLimit.number = 100
	b.joueur("id-1", "Un.1111", "un@exemple.test")
	const deux, trois = "id-2", "id-3"
	noms := map[string]string{deux: "Deux.2222", trois: "Trois.3333"}
	demander := func(id, courriel string) string {
		b.Helper()
		code, _ := b.request(id, noms[id], courriel, guilde)
		b.attendu("demande", code, 202)
		_, _, lien := b.dernier(courriel)
		return lien
	}
	previewPairing := func(lien string) string {
		return b.demander("POST", "/api/email-links/preview", "", map[string]string{"token": lien})
	}
	confirmEmailLink := func(lien string) string {
		return b.demander("POST", "/api/email-links/confirm", "", map[string]string{"token": lien, "password_proof": preuveDe("mdp")})
	}

	ancien := demander(deux, "deux@exemple.test")
	nouveau := demander(deux, "deux.bis@exemple.test")
	b.attendu("un nouveau lien annule le précédent", previewPairing(ancien)+" "+previewPairing(nouveau), "403 invalid_link 200")

	// Adresse prise : même réponse, un mail qui le dit, et l'ancien lien annulé
	// comme avec une adresse libre.
	code, libre := b.request(deux, noms[deux], "libre@exemple.test", guilde)
	code2, prise := b.request(trois, noms[trois], "un@exemple.test", guilde)
	b.attendu("réponses identiques", fmt.Sprint(code2, prise), fmt.Sprint(code, libre))
	sujet, _, lien := b.dernier("un@exemple.test")
	b.attendu("mail d'adresse prise", sujet+lien, "Vous avez déjà un compte")
	attente := demander(trois, "trois@exemple.test")
	demander(trois, "un@exemple.test")
	b.attendu("ancien lien annulé", previewPairing(attente), "403 invalid_link")

	_, connu := b.poster("/api/password-resets", "", map[string]string{"email": "un@exemple.test"})
	_, inconnu := b.poster("/api/password-resets", "", map[string]string{"email": "personne@exemple.test"})
	b.attendu("oubli, réponses identiques", connu, inconnu)
	_, _, oubli := b.dernier("un@exemple.test")
	b.attendu("adresse inconnue : aucun mail", b.smtp.nombre("personne@exemple.test"), 0)
	b.attendu("lien d'oubli", oubli != "", true)

	lien = demander(deux, "deux@exemple.test")
	b.sql("UPDATE email_links SET expires_at = now() - interval '1 second'")
	b.attendu("lien expiré", previewPairing(lien)+" "+confirmEmailLink(lien), "403 invalid_link 403 invalid_link")
	b.attendu("lien inventé", confirmEmailLink("x"), "403 invalid_link")

	// Deux comptes demandent la même adresse : le premier qui confirme l'a.
	b.interne().accountEmailLimit.number = 100
	lien2, lien3 := demander(deux, "partage@exemple.test"), demander(trois, "partage@exemple.test")
	b.attendu("premier", confirmEmailLink(lien2), 201)
	b.attendu("second", confirmEmailLink(lien3), "409 email_taken")
	b.attendu("lien consommé quand même", confirmEmailLink(lien3), "403 invalid_link")
}

func TestMotDePasse(t *testing.T) {
	b := monterComptes(t, nil)
	site := b.joueur("id-1", "Un.1111", "un@exemple.test")
	_, v := b.signIn("un@exemple.test", "mdp")
	autre := fmt.Sprint(v["token"])
	pc := b.createPairingCode(site, "PC")
	b.demander("PUT", "/api/vault", site, map[string]string{"vault": coffreA})
	changer := func(preuve string, coffre any) string {
		return b.demander("PUT", "/api/password", site, map[string]any{"password_proof": preuveDe(preuve), "new_password_proof": preuveDe("neuf"), "vault": coffre})
	}
	b.attendu("mauvais mot de passe", changer("faux", nil), "403 invalid_credentials")
	b.attendu("coffre oublié", b.demander("PUT", "/api/password", site, map[string]any{"password_proof": preuveDe("mdp"), "new_password_proof": preuveDe("neuf")}), "400 bad_request")
	b.attendu("coffre illisible", changer("mdp", "x"), "400 bad_request")
	b.attendu("autre session intacte", b.demander("GET", "/api/account", autre, nil), 200)

	nouveau := strings.Replace(coffreA, "v1.A", "v1.B", 1)
	b.demander("POST", "/api/password-resets", "", map[string]string{"email": "un@exemple.test"})
	_, _, lien := b.dernier("un@exemple.test")
	b.attendu("changement", changer("mdp", nouveau), 200)
	b.attendu("lien d'oubli annulé", b.demander("POST", "/api/email-links/preview", "", map[string]string{"token": lien}), "403 invalid_link")
	_, v = b.appel("GET", "/api/vault", site, nil)
	b.attendu("coffre remplacé", v["vault"], nouveau)
	b.attendu("autre session fermée", b.demander("GET", "/api/account", autre, nil), "401 invalid_token")
	b.attendu("appareil gardé", b.demander("POST", "/api/logs", pc, nil), "422 invalid_log")
	code, _ := b.signIn("un@exemple.test", "mdp")
	b.attendu("ancien mot de passe", code, 403)
	code, _ = b.signIn("un@exemple.test", "neuf")
	b.attendu("nouveau mot de passe", code, 201)

	// Oubli : le coffre et toutes les sessions du site tombent.
	b.demander("POST", "/api/password-resets", "", map[string]string{"email": "un@exemple.test"})
	_, texte, lien := b.dernier("un@exemple.test")
	b.attendu("mail d'oubli", strings.Contains(texte, "1 heure"), true)
	_, v = b.poster("/api/email-links/preview", "", map[string]string{"token": lien})
	b.attendu("but", v["purpose"], reinitialisation)
	code, v = b.poster("/api/email-links/confirm", "", map[string]string{"token": lien, "password_proof": preuveDe("encore")})
	b.attendu("réinitialisation", code, 201)
	b.attendu("ancienne session", b.demander("GET", "/api/account", site, nil), "401 invalid_token")
	site = fmt.Sprint(v["token"])
	b.attendu("coffre perdu", b.demander("GET", "/api/vault", site, nil), "404 vault_empty")
	b.attendu("appareil gardé après l'oubli", b.demander("POST", "/api/logs", pc, nil), "422 invalid_log")
	code, _ = b.signIn("un@exemple.test", "encore")
	b.attendu("mot de passe réinitialisé", code, 201)
}

func TestSuppression(t *testing.T) {
	b := monterComptes(t, nil)
	verifierVide := func(quoi string, listTokens ...string) {
		b.Helper()
		for _, j := range listTokens {
			b.attendu(quoi+" : accès fermé", b.demander("GET", "/api/logs/1", j, nil), "401 invalid_token")
		}
		var n int
		b.base.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM accounts WHERE id <> $1 AND (email IS NOT NULL OR password_hash IS NOT NULL OR vault IS NOT NULL))
			+ (SELECT count(*) FROM account_guilds WHERE account_id <> $1) + (SELECT count(*) FROM email_links)`, b.account).Scan(&n)
		b.attendu(quoi+" : données restantes", n, 0)
	}
	site := b.joueur("id-1", "Un.1111", "un@exemple.test")
	var account string
	b.base.QueryRow(context.Background(), "SELECT id::text FROM accounts WHERE name = 'Un.1111'").Scan(&account)
	pc := b.createPairingCode(site, "PC")
	b.demander("PUT", "/api/vault", site, map[string]string{"vault": coffreA})
	b.demander("POST", "/api/password-resets", "", map[string]string{"email": "un@exemple.test"})
	b.dernier("un@exemple.test")
	b.attendu("mauvais mot de passe", b.demander("POST", "/api/account/deletion", site, map[string]string{"password_proof": preuveDe("faux")}), "403 invalid_credentials")
	b.attendu("suppression", b.demander("POST", "/api/account/deletion", site, map[string]string{"password_proof": preuveDe("mdp")}), 200)
	verifierVide("suppression", site, pc)

	// Même ligne, de nouveau non vérifiée ; l'adresse est libre.
	b.interne().emailLimit.number, b.interne().emailLimit.buckets = 100, nil
	b.request("id-1", "Un.1111", "un@exemple.test", guilde)
	b.interne().mailer.Wait()
	b.attendu("compte retrouvé", b.scan("SELECT id || ' ' || (password_hash IS NOT NULL) FROM accounts WHERE name = 'Un.1111'"), account+" false")
	site = b.joueur("id-1", "Un.1111", "un@exemple.test")
	pc = b.createPairingCode(site, "PC")
	if err := b.base.detachByName(context.Background(), "Un.1111"); err != nil {
		t.Fatal(err)
	}
	verifierVide("ligne de commande", site, pc)
	if b.base.detachByName(context.Background(), "Personne.0000") == nil {
		t.Error("compte inconnu accepté")
	}
}

const (
	guildeC  = "BBBBBBBB-0000-0000-0000-000000000002"
	ailleurs = "CCCCCCCC-0000-0000-0000-000000000003"
	zero     = "00000000-0000-0000-0000-000000000000"
)

// membre ouvre un compte vérifié avec ces guildes, et associe un PC.
func (b *bancComptes) membre(id, nom string, guildes ...string) (site, pc string) {
	b.Helper()
	site = b.joueur(id, nom, id+"@exemple.test")
	code, _ := b.prove(id, nom, guildes...) // à la place de celles de « joueur »
	b.attendu("preuve", code, 200)
	return site, b.createPairingCode(site, "PC")
}

func (b *bancComptes) envoi(jeton, contenu, voulu string) {
	b.Helper()
	code, v := b.appel("POST", "/api/logs", jeton, []byte("EVTC"+contenu))
	b.attendu("envoi", fmt.Sprint(code, v["id"], v["duplicate"]), voulu)
}

// fightsOf returns the fights that belong to a guild, the most recent first.
func (b *bancComptes) fightsOf(guild string) string {
	b.Helper()
	return b.scan(`SELECT coalesce(string_agg(id::text, ' ' ORDER BY started_at DESC, id DESC), '') FROM fights
		WHERE EXISTS (SELECT 1 FROM logs l JOIN uploads u ON u.log_id = l.id WHERE l.fight_id = fights.id AND u.guild_id = $1)`, guild)
}

// guildsOf returns the guilds of a fight, empty if it has none.
func (b *bancComptes) guildsOf(fight int) string {
	b.Helper()
	return b.scan(`SELECT coalesce(string_agg(DISTINCT u.guild_id, ' '), '') FROM logs l JOIN uploads u ON u.log_id = l.id WHERE l.fight_id = $1`, fight)
}

// readable compares the list, its pages and the fights 0 to n, and returns the
// fights this token reads, or a visitor without one.
func (b *bancComptes) readable(token string, n int) string {
	b.Helper()
	s := " "
	for page := 1; ; page++ {
		code, v := b.appel("GET", fmt.Sprintf("/api/fights?per_page=1&page=%d", page), token, nil)
		b.attendu("list", code, 200)
		l, _ := v["fights"].([]any)
		if len(l) == 0 {
			b.attendu("total", v["total"], page-1)
			break
		}
		s += fmt.Sprint(l[0].(map[string]any)["id"], " ")
	}
	for id := range n + 1 {
		wanted := 404
		if strings.Contains(s, fmt.Sprintf(" %d ", id)) {
			wanted = 200
		}
		code, _ := b.appel("GET", fmt.Sprint("/api/fights/", id), token, nil)
		b.attendu(fmt.Sprint("fight ", id), code, wanted)
		code, _ = b.appel("GET", fmt.Sprint("/api/fights/", id, "/details"), token, nil)
		b.attendu(fmt.Sprint("details ", id), code, wanted)
	}
	return strings.TrimSpace(s)
}

func jour(n int, joueurs ...string) string {
	return combatEI(7, true, fmt.Sprintf("2026-01-%02d 20:00:00 +00:00", n), 9000, joueurs...)
}

func TestGuildePortee(t *testing.T) {
	b := monterComptes(t, nil)
	un, pcUn := b.membre("id-1", "Un.1111", strings.ToLower(guilde))
	deux, _ := b.membre("id-2", "Deux.2222", guildeC)
	trois, pcTrois := b.membre("id-3", "Trois.3333", guildeC, guilde)
	tous := []string{"x.1@" + guildeC, "x.2@" + ailleurs}
	for i, cas := range []struct{ pc, moi string }{
		{pcUn, "Un.1111@" + strings.ToLower(guilde)}, // 1 : la sienne, sans tenir compte de la casse
		{pcUn, "Un.1111@" + guildeC},                 // 2 : il n'en est pas membre : sa seule guilde
		{pcUn, "Un.1111@" + ailleurs},                // 3 : unknown to this server: his only guild
		{pcUn, "Un.1111"},                            // 4 : valeur absente
		{pcUn, "Un.1111@"},                           // 5 : vide
		{pcUn, "Un.1111@" + zero},                    // 6 : à zéro
		{pcUn, "x.3@" + guildeC},                     // 7 : expéditeur absent du log
		{pcTrois, "Trois.3333@" + guildeC},           // 8 : membre des deux, il porte C
		{pcTrois, "Trois.3333@" + guilde},            // 9 : il porte A
		{pcTrois, "Trois.3333"},                      // 10 : deux guildes, aucune portée : à classer
		{pcTrois, "x.3"},                             // 11 : deux guildes, absent du log : à classer
		{deux, "Deux.2222@" + guildeC},               // 12 : depuis le site
	} {
		b.envoi(cas.pc, jour(i+1, append(tous, cas.moi)...), fmt.Sprint(202, " ", i+1, " false"))
	}
	b.attendu("avant conversion", b.readable("", 12), "")
	b.attendu("son log en attente", b.demander("GET", "/api/logs/1", un, nil), 200)
	b.attendu("celui d'un autre", b.demander("GET", "/api/logs/8", un, nil), "404 log_not_found")
	b.vider()
	b.attendu("guilde A", b.fightsOf(guilde), "9 7 6 5 4 3 2 1")
	b.attendu("guilde C", b.fightsOf(guildeC), "12 8")
	b.attendu("to be assigned", b.guildsOf(10)+b.guildsOf(11), "")
	for reader, token := range map[string]string{"visitor": "", "device": pcUn, "session": un} {
		b.attendu("every fight, for a "+reader, b.readable(token, 13), "12 11 10 9 8 7 6 5 4 3 2 1")
	}
	b.attendu("log of another member of the guild", b.demander("GET", "/api/logs/9", un, nil), "404 log_not_found")
	b.attendu("son log, combat à classer", b.demander("GET", "/api/logs/10", trois, nil), 200)
	_, private := b.appel("GET", "/api/logs/8", un, nil)
	_, unknown := b.appel("GET", "/api/logs/99", un, nil)
	b.attendu("private like unknown", private, unknown)
	var brute string
	b.base.QueryRow(context.Background(), "SELECT represented_guilds->>'Un.1111' FROM logs WHERE id = 1").Scan(&brute)
	b.attendu("guilde portée gardée telle quelle", brute, strings.ToLower(guilde))

	// Un log déjà attribué ne change plus.
	b.prove("id-1", "Un.1111", guildeC)
	b.envoi(pcUn, jour(4, append(tous, "Un.1111")...), "200 4 true")
	b.attendu("attribution gardée", b.guildsOf(4), guilde)
}

func TestDoublonsEtDeparts(t *testing.T) {
	b := monterComptes(t, nil)
	un, pcUn := b.membre("id-1", "Un.1111", guilde)
	_, pcDeux := b.membre("id-2", "Deux.2222", guildeC, guilde)
	_, pcTrois := b.membre("id-3", "Trois.3333", guilde, guildeC)
	trio := []string{"Un.1111@" + guilde, "Deux.2222@" + guildeC, "Trois.3333@" + ailleurs}

	// 1 : doublon pendant l'attente. 2 : après la conversion. 3 : guilde
	// étrangère à un membre de deux guildes, donc à classer.
	b.envoi(pcUn, jour(1, trio...), "202 1 false")
	b.envoi(pcDeux, jour(1, trio...), "200 1 true")
	b.envoi(pcUn, jour(2, trio...), "202 2 false")
	b.envoi(pcTrois, jour(3, trio...), "202 3 false")
	b.prove("id-2", "Deux.2222", guildeC) // son envoi reste figé
	b.vider()
	b.attendu("guilde A", b.fightsOf(guilde), "2 1")
	b.attendu("guilde C", b.fightsOf(guildeC), "1")
	b.envoi(pcDeux, jour(2, trio...), "200 2 true")
	b.envoi(pcTrois, jour(2, trio...), "200 2 true")
	b.envoi(pcUn, jour(3, trio...), "200 3 true")
	b.attendu("guilde A, avec les doublons", b.fightsOf(guilde), "3 2 1")
	b.attendu("guilde C, avec les doublons", b.fightsOf(guildeC), "2 1")

	// Même combat, autre fichier : réunion des guildes.
	b.envoi(pcDeux, combatEI(7, false, "2026-01-03 20:00:01 +00:00", 8000, "Un.1111", "Deux.2222@"+guildeC, "Trois.3333"), "202 4 false")
	b.vider()
	b.attendu("combat réuni", b.fightsOf(guildeC)+" / "+b.fightsOf(guilde), "3 2 1 / 3 2 1")

	// L'expéditeur change de nom, puis de guilde, entre l'envoi et la conversion.
	b.envoi(pcUn, jour(5, "Un.1111@"+guilde, "x.1"), "202 5 false")
	b.prove("id-1", "Neuf.1111", guildeC)
	b.vider()
	quatre, _ := b.membre("id-4", "Quatre.4444", guilde)
	b.attendu("gardés par la guilde", b.fightsOf(guilde), "4 3 2 1")
	b.attendu("rien de plus à sa nouvelle guilde", b.fightsOf(guildeC), "3 2 1")

	// Suppression du compte : ses combats restent à sa guilde.
	b.attendu("suppression", b.demander("POST", "/api/account/deletion", un, map[string]string{"password_proof": preuveDe("mdp")}), 200)
	b.attendu("combats gardés", b.fightsOf(guilde), "4 3 2 1")

	// An old proof does not hide a fight.
	b.sql("UPDATE accounts SET membership_verified_at = now() - interval '31 days'")
	b.attendu("preuve périmée", b.readable(quatre, 5), "4 3 2 1")
	b.attendu("log d'un autre", b.demander("GET", "/api/logs/3", quatre, nil), "404 log_not_found")
}

func (b *bancComptes) aClasser(jeton string) string {
	b.Helper()
	code, v := b.appel("GET", "/api/assignments", jeton, nil)
	b.attendu("liste à classer", code, 200)
	s := fmt.Sprint(v["total"], ":")
	for _, c := range v["fights"].([]any) {
		c := c.(map[string]any)
		s += fmt.Sprintf(" %v(%d)", c["log_id"], len(c["guild_ids"].([]any)))
	}
	return s
}

func TestClassement(t *testing.T) {
	const guildeD = "DDDDDDDD-0000-0000-0000-000000000004"
	b := monterComptes(t, func(conf *Config) {
		conf.DatabaseURL = withPool(conf.DatabaseURL, parallelPool)
	})
	un, pcUn := b.membre("id-1", "Un.1111", guilde, guildeC)
	deux, pcDeux := b.membre("id-2", "Deux.2222", guilde, guildeC, guildeD)
	trois, _ := b.membre("id-3", "Trois.3333", guilde)
	choisir := func(jeton, g string, logs ...int) string {
		b.Helper()
		return b.demander("POST", "/api/assignments", jeton, map[string]any{"logs": logs, "guild_id": g})
	}
	for i := range 6 {
		b.envoi(pcUn, jour(i+1, "Un.1111@"+ailleurs, "Deux.2222"), fmt.Sprint("202 ", i+1, " false"))
	}
	b.envoi(pcDeux, jour(1, "Un.1111@"+ailleurs, "Deux.2222"), "200 1 true")
	b.attendu("pas encore converti", b.aClasser(un), "0:")
	b.attendu("choix avant conversion", choisir(un, guilde, 1), "409 not_assignable")
	b.vider()
	b.attendu("liste", b.aClasser(un), "6: 6(2) 5(2) 4(2) 3(2) 2(2) 1(2)")
	b.attendu("chacun la sienne", b.aClasser(deux), "1: 1(3)")
	b.attendu("rien à classer", b.aClasser(trois), "0:")
	_, v := b.appel("GET", "/api/assignments", un, nil)
	c := v["fights"].([]any)[5].(map[string]any)
	b.attendu("combat reconnaissable", fmt.Sprint(c["boss_name"], c["result"], c["started_at"], c["duration_ms"]), "Bossdown2026-01-01T20:00:00Z9000")

	b.attendu("liste refusée", b.demander("GET", "/api/assignments", pcUn, nil), "403 insufficient_scope")
	b.attendu("choix refusé", choisir(pcUn, guilde, 1), "403 insufficient_scope")
	b.attendu("guilde non candidate à l'envoi", choisir(un, guildeD, 1), "409 not_assignable")
	b.attendu("foreign guild", choisir(un, ailleurs, 1), "409 not_assignable")
	b.attendu("log d'un autre", choisir(trois, guilde, 2), "409 not_assignable")
	b.attendu("un seul mauvais : rien n'est classé", choisir(un, guilde, 2, 3, 99), "409 not_assignable")
	b.attendu("liste vide", choisir(un, guilde), "400 bad_request")
	b.attendu("intacte", b.aClasser(un), "6: 6(2) 5(2) 4(2) 3(2) 2(2) 1(2)")

	b.attendu("plusieurs combats", choisir(un, strings.ToLower(guilde), 2, 3, 3), 200)
	b.attendu("une seule fois", choisir(un, guildeC, 3), "409 not_assignable")
	b.attendu("donnés à la guilde", b.fightsOf(guilde), "3 2")
	b.envoi(pcUn, jour(2, "Un.1111@"+ailleurs, "Deux.2222"), "200 2 true")
	b.attendu("renvoyé, le choix reste", b.guildsOf(2), guilde)
	b.attendu("choix de l'autre expéditeur", choisir(deux, guildeD, 1), 200)
	b.attendu("sans effet sur le sien", b.aClasser(un), "4: 6(2) 5(2) 4(2) 1(2)")

	// Deux choix différents en même temps : un seul l'emporte.
	var g sync.WaitGroup
	var m sync.Mutex
	codes := map[string]int{}
	for i := range 10 {
		g.Go(func() {
			c := choisir(un, []string{guilde, guildeC}[i%2], 4, 5)
			m.Lock()
			codes[c]++
			m.Unlock()
		})
	}
	g.Wait()
	b.attendu("double choix", fmt.Sprint(codes), "map[200:1 409 not_assignable:9]")

	// Preuve périmée, puis guilde quittée : il n'en reste qu'une, elle est choisie seule.
	b.sql("UPDATE accounts SET membership_verified_at = now() - interval '31 days' WHERE name = 'Un.1111'")
	b.attendu("preuve périmée", choisir(un, guilde, 1), "403 membership_expired")
	b.attendu("liste périmée", b.demander("GET", "/api/assignments", un, nil), "403 membership_expired")
	b.prove("id-1", "Un.1111", guilde, guildeD)
	b.attendu("plus rien à classer", b.aClasser(un), "0:")
	b.attendu("choix automatique", b.guildsOf(6), guilde)

	// Plus aucune candidate : rien n'est demandé.
	b.envoi(pcDeux, jour(8, "x.1"), "202 7 false")
	b.vider()
	b.prove("id-2", "Deux.2222")
	b.attendu("parti de tout", b.aClasser(deux), "0:")
	b.attendu("combat sans guilde", b.guildsOf(7), "")
	b.attendu("lisible quand même", b.demander("GET", "/api/fights/7", "", nil), 200)

	// Guild left before the conversion: the list settles what has one choice left.
	b.prove("id-2", "Deux.2222", guilde, guildeC)
	b.attendu("revenu", b.aClasser(deux), "1: 7(2)")
	b.envoi(pcDeux, jour(9, "x.1"), "202 8 false")
	b.prove("id-2", "Deux.2222", guilde)
	b.attendu("settled by the proof", b.guildsOf(7), guilde)
	b.vider()
	b.attendu("converted after the proof", b.guildsOf(8), "")
	b.attendu("guild left", b.aClasser(deux), "0:")
	b.attendu("settled by the list", b.guildsOf(8), guilde)
}

// Le même fichier, envoyé par des membres de deux guildes pendant qu'il est
// converti, appartient aux deux quel que soit l'ordre.
func TestDoublonsSimultanes(t *testing.T) {
	b := monterComptes(t, func(c *Config) { c.DatabaseURL = withPool(c.DatabaseURL, parallelPool) })
	_, un := b.membre("id-1", "Un.1111", guilde, guildeC)
	_, deux := b.membre("id-2", "Deux.2222", guilde, guildeC)
	fini := make(chan struct{})
	var conversion, g sync.WaitGroup
	conversion.Go(func() {
		for {
			select {
			case <-fini:
				b.vider()
				return
			default:
				b.vider()
			}
		}
	})
	for i := range 20 {
		contenu := []byte("EVTC" + jour(i+1, "Un.1111@"+guilde, "Deux.2222@"+guildeC))
		for _, pc := range []string{un, deux, un, deux} {
			g.Go(func() {
				time.Sleep(time.Duration(i) * 10 * time.Millisecond)
				if code, _ := b.appel("POST", "/api/logs", pc, contenu); code != 200 && code != 202 {
					t.Errorf("envoi : %d", code)
				}
			})
		}
	}
	g.Wait()
	close(fini)
	conversion.Wait()
	var combats, a, c int
	b.base.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM fights), count(*) FILTER (WHERE account_name = 'Un.1111' AND guild_id = $1),
		count(*) FILTER (WHERE account_name = 'Deux.2222' AND guild_id = $2) FROM uploads`, guilde, guildeC).Scan(&combats, &a, &c)
	b.attendu("combats, envois à A, envois à C", fmt.Sprint(combats, a, c), "20 20 20")
}

func TestAppartenance(t *testing.T) {
	b := monterComptes(t, nil)
	site := b.joueur("id-1", "Un.1111", "un@exemple.test")
	pc := b.createPairingCode(site, "PC")
	b.sql("UPDATE accounts SET membership_verified_at = now() - interval '31 days'")
	b.attendu("preuve périmée", b.demander("GET", "/api/assignments", site, nil), "403 membership_expired")
	b.attendu("lecture toujours permise", b.demander("GET", "/api/fights", site, nil), 200)
	code, v := b.appel("POST", "/api/logs", pc, []byte("EVTC1"))
	b.attendu("envoi toujours permis", code, 202)
	b.attendu("son log", b.demander("GET", fmt.Sprintf("/api/logs/%v", v["id"]), site, nil), 200)

	prouver := func(id string, guildes ...string) (int, map[string]any) {
		challenge, fin := b.challenge()
		return b.poster("/api/membership", site, map[string]string{"challenge": challenge, "subtoken": b.sousCle(challenge, fin, id, "Un.2222", guildList(guildes), nil)})
	}
	code, v = prouver("id-9", guilde)
	b.attendu("clé d'un autre", fmt.Sprint(code, v["code"]), "409different_account")
	b.attendu("toujours périmée", b.demander("GET", "/api/assignments", site, nil), "403 membership_expired")
	code, v = prouver("id-1", guilde)
	b.attendu("preuve", fmt.Sprint(code, v["account_name"], v["guild_count"], v["login_method"]), "200Un.22221password")
	b.attendu("classement rendu", b.demander("GET", "/api/assignments", site, nil), 200)

	// A proof no longer extends a device: only an accepted upload does.
	expire := b.createPairingCode(site, "Vieux PC")
	b.sql("UPDATE tokens SET expires_at = now() + interval '1 hour' WHERE name = 'PC'")
	b.sql("UPDATE tokens SET expires_at = now() - interval '1 second' WHERE name = 'Vieux PC'")
	extended := func() (long bool) {
		b.base.QueryRow(context.Background(), "SELECT expires_at > now() + interval '47 hours' FROM tokens WHERE name = 'PC'").Scan(&long)
		return
	}
	prouver("id-1", guilde)
	b.attendu("not extended by a proof", extended(), false)
	b.attendu("appareil expiré", b.demander("POST", "/api/logs", expire, nil), "401 invalid_token")

	code, v = prouver("id-1")
	b.attendu("départ", fmt.Sprint(code, v["guild_count"]), "200 0")
	b.attendu("nothing to assign", b.aClasser(site), "0:")
	b.attendu("upload without a guild", b.demander("POST", "/api/logs", pc, nil), "422 invalid_log")
	code, _ = b.appel("POST", "/api/logs", pc, []byte("EVTC1"))
	b.attendu("extended without a guild", fmt.Sprint(code, extended()), "200 true")
	b.attendu("device kept", b.demander("GET", "/api/logs/1", pc, nil), 200)
}

// Le droit d'envoyer est relu à chaque envoi, quelles que soient les portées du jeton.
func TestEnvoiNonVerifie(t *testing.T) {
	b := monterComptes(t, nil)
	b.request("id-1", "Un.1111", "un@exemple.test", guilde)
	b.interne().mailer.Wait()
	var compte int64
	b.base.QueryRow(context.Background(), "SELECT id FROM accounts WHERE name = 'Un.1111'").Scan(&compte)
	_, pc, err := createToken(context.Background(), b.base, "device", &compte, "PC", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	b.attendu("compte non vérifié", b.demander("POST", "/api/logs", pc, nil), "403 account_not_verified")
	b.sql("UPDATE accounts SET email = 'un@exemple.test', password_hash = 'x' WHERE id = $1", compte)
	b.attendu("compte vérifié", b.demander("POST", "/api/logs", pc, nil), "422 invalid_log")

	// Account deleted between the check and the write: nothing is stored.
	b.envoi(pc, jour(1, "Un.1111"), "202 1 false")
	b.sql("UPDATE accounts SET email = NULL, password_hash = NULL WHERE id = $1", compte)
	err = pgx.BeginFunc(context.Background(), b.base, func(tx pgx.Tx) error {
		return b.interne().recordUpload(context.Background(), tx, 1, Token{Account: &compte, Verified: true})
	})
	b.attendu("deleted during the upload", err, errNotVerified)
}

func TestConcurrence(t *testing.T) {
	b := monterComptes(t, func(c *Config) { c.DatabaseURL = withPool(c.DatabaseURL, parallelPool) })
	// Un même lien, confirmé dix fois à la fois.
	b.request("id-1", "Un.1111", "un@exemple.test", guilde)
	_, _, lien := b.dernier("un@exemple.test")
	liens := []string{}
	for range 10 {
		liens = append(liens, lien)
	}
	confirmEmailLink := func(liens []string) string {
		var g sync.WaitGroup
		var m sync.Mutex
		codes := map[string]int{}
		for _, lien := range liens {
			g.Go(func() {
				c := b.demander("POST", "/api/email-links/confirm", "", map[string]string{"token": lien, "password_proof": preuveDe("mdp")})
				m.Lock()
				codes[c]++
				m.Unlock()
			})
		}
		g.Wait()
		return fmt.Sprint(codes)
	}
	b.attendu("un lien", confirmEmailLink(liens), "map[201:1 403 invalid_link:9]")

	// Une même adresse, confirmée par cinq comptes à la fois.
	b.interne().emailLimit.number = 100
	liens = nil
	for i := range 5 {
		b.request(fmt.Sprint("autre-", i), fmt.Sprint("Autre.", i), "partage@exemple.test", guilde)
		_, _, lien := b.dernier("partage@exemple.test")
		liens = append(liens, lien)
	}
	b.attendu("une adresse", confirmEmailLink(liens), "map[201:1 409 email_taken:4]")
}

func TestDebitDesMails(t *testing.T) {
	b := monterComptes(t, nil)
	b.interne().signinLimit.number = 2
	for _, courriel := range []string{"personne@exemple.test", "autre@exemple.test"} {
		for i, voulu := range []string{"202", "202", "202", "429 rate_limited"} {
			b.attendu(fmt.Sprint("oubli ", i), b.demander("POST", "/api/password-resets", "", map[string]string{"email": courriel}), voulu)
		}
		for i, voulu := range []int{403, 403, 429} {
			code, _ := b.signIn(courriel, "x")
			b.attendu(fmt.Sprint("connexion ", i), code, voulu)
		}
	}
	for i := range 6 {
		voulu := "202 <nil>"
		if i == 5 {
			voulu = "429 rate_limited"
		}
		code, v := b.request("id-1", "Un.1111", fmt.Sprintf("a%d@exemple.test", i), guilde)
		b.attendu("adresses différentes, même compte", fmt.Sprintf("%d %v", code, v["code"]), voulu)
	}
	b.interne().mailer.Wait()
}

func TestPannesDeMail(t *testing.T) {
	b := monterComptes(t, nil)
	b.smtp.refus = true
	b.request("id-1", "Un.1111", "un@exemple.test", guilde)
	b.interne().mailer.Wait()
	b.smtp.Lock()
	b.smtp.refus, b.smtp.sansTLS = false, true
	b.smtp.Unlock()
	b.request("id-1", "Un.1111", "un@exemple.test", guilde)
	b.interne().mailer.Wait()
	s := b.journal.String()
	b.attendu("échecs journalisés", strings.Contains(s, "envoi : code 550") && strings.Contains(s, "STARTTLS : code 502"), true)
	b.attendu("adresse absente du journal", strings.Contains(s, "exemple.test"), false)
	b.attendu("sans TLS, aucun mail", b.smtp.nombre("un@exemple.test"), 0)

	ferme := monterComptes(t, func(c *Config) { c.SMTP = SMTPConfig{} })
	code, v := ferme.request("id-1", "Un.1111", "un@exemple.test", guilde)
	ferme.attendu("création fermée", fmt.Sprint(code, v["code"]), "503email_disabled")
	ferme.attendu("défi non consommé", ferme.scan("SELECT count(*)::text FROM challenges"), "1")
	ferme.attendu("oubli fermé", ferme.demander("POST", "/api/password-resets", "", map[string]string{"email": "un@exemple.test"}), "503 email_disabled")
	ferme.attendu("le reste marche", ferme.demander("GET", "/api/fights", ferme.jeton, nil), 200)
}

func TestConfigSMTP(t *testing.T) {
	bon := map[string]string{"SITE_URL": "https://site.example/", "SMTP_HOST": "smtp.example", "SMTP_FROM": "Portail <robot@site.example>"}
	for quoi, cas := range map[string]struct {
		regler map[string]string
		ok     bool
	}{
		"complète": {nil, true}, "fermée": {map[string]string{"SMTP_HOST": "", "SITE_URL": ""}, true},
		"site absent": {map[string]string{"SITE_URL": ""}, false}, "site en http": {map[string]string{"SITE_URL": "http://site.example"}, false},
		"site local": {map[string]string{"SITE_URL": "http://localhost:4321"}, true}, "sans expéditeur": {map[string]string{"SMTP_FROM": ""}, false},
		"expéditeur piégé":      {map[string]string{"SMTP_FROM": "a@b.example\r\nBcc: c@d.example"}, false},
		"utilisateur seul":      {map[string]string{"SMTP_USER": "u"}, false},
		"mot de passe sans TLS": {map[string]string{"SMTP_USER": "u", "SMTP_PASSWORD": "m", "SMTP_DISABLE_TLS": "true"}, false},
	} {
		for _, n := range []string{"SITE_URL", "SMTP_HOST", "SMTP_FROM", "SMTP_USER", "SMTP_PASSWORD", "SMTP_PASSWORD_FILE", "SMTP_DISABLE_TLS"} {
			v, regle := cas.regler[n]
			if !regle {
				v = bon[n]
			}
			t.Setenv(n, v)
		}
		c, err := readSMTPConfig(587)
		if (err == nil) != cas.ok {
			t.Errorf("%s : %v", quoi, err)
		}
		if quoi == "complète" && c.Site != "https://site.example" {
			t.Errorf("site : %s", c.Site)
		}
	}
	if !adresseLocale(&net.TCPAddr{IP: net.IPv4(10, 1, 2, 3), Port: 25}) || adresseLocale(&net.TCPAddr{IP: net.IPv4(203, 0, 113, 1), Port: 25}) {
		t.Error("adresse locale mal reconnue")
	}
}

// TestMigrationDepuisV1 part d'une base de la version précédente, avec des données.
func TestMigrationDepuisV1(t *testing.T) {
	ctx, adresse, dossier := context.Background(), baseVide(t), t.TempDir()
	c, err := pgx.Connect(ctx, adresse)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	contenu := []byte("EVTC" + combatEI(7, true, "2026-01-01 20:00:00 +00:00", 9000, "a.1"))
	os.MkdirAll(filepath.Join(dossier, "logs"), 0o700)
	os.WriteFile(filepath.Join(dossier, "logs", "a.evtc"), contenu, 0o600)
	adminLog := []byte("EVTC" + jour(2, "Un.1111@"+guilde)) // sent with the admin token
	os.WriteFile(filepath.Join(dossier, "logs", "b.evtc"), adminLog, 0o600)
	for _, requete := range []string{
		"CREATE TABLE migrations (version integer PRIMARY KEY, faite_le timestamptz NOT NULL DEFAULT now())", migrations[0], "INSERT INTO migrations (version) VALUES (1)",
		"INSERT INTO comptes (gw2_id, nom, verifie_le) VALUES ('ID-1', 'Un.1111', now())",
		"INSERT INTO jetons (genre, nom, portees, empreinte) VALUES ('admin', 'A', '{envoi,lecture}', '" + hashSecret("admin") + "')",
		"INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le) VALUES ('site', 1, 'S', '{envoi,lecture,gestion}', '" + hashSecret("site") + "', now() + interval '1 day')",
		"INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le) VALUES ('appareil', 1, 'P', '{envoi}', '" + hashSecret("pc") + "', now() + interval '1 day')",
		"INSERT INTO codes VALUES ('x', 2, now() + interval '1 minute')",
		`INSERT INTO combats (boss_id, boss_nom, resultat, cm, cm_legendaire, echelle, debut, duree_ms, cibles, comptes, log_id)
			VALUES (7, 'Boss', 'down', true, false, 97, '2026-01-01 20:00:00+00', 9000, '[]', 'a.1', 1)`,
		"INSERT INTO joueurs (combat_id, compte, personnage, specialisation, groupe) VALUES (1, 'a.1', 'P', 'Herald', 1)",
		"INSERT INTO logs (sha256, chemin, taille, jeton_id, etat, combat_id) VALUES ('" + hashSecret(string(contenu)) + "', 'logs/a.evtc', 1, 2, 'termine', 1)",
		"INSERT INTO logs (sha256, chemin, taille, jeton_id) VALUES ('" + hashSecret(string(adminLog)) + "', 'logs/b.evtc', 1, 1)",
	} {
		if _, err := c.Exec(ctx, requete); err != nil {
			t.Fatalf("%v : %.60s", err, requete)
		}
	}
	b := monterComptes(t, func(conf *Config) { conf.DatabaseURL, conf.DataDir = adresse, dossier })
	for _, j := range []string{"admin", "site", "pc"} {
		b.attendu("jeton révoqué "+j, b.demander("GET", "/api/logs/1", j, nil), "401 invalid_token")
	}
	site := b.joueur("id-1", "Un.1111", "un@exemple.test")
	_, v := b.appel("GET", "/api/account", site, nil)
	b.attendu("même compte", v["account_id"], 1)

	b.vider()
	// Le compte n'avait pas de guilde connue à l'envoi : renvoyer le log suffit.
	b.attendu("ancien combat sans guilde", b.guildsOf(1), "")
	b.envoi(site, strings.TrimPrefix(string(contenu), "EVTC"), "200 1 true")
	b.attendu("ancien combat à la guilde", b.guildsOf(1), guilde)

	// The admin log is kept and converted, but belongs to no guild.
	var kept string
	b.base.QueryRow(ctx, "SELECT status || ' ' || fight_id FROM logs WHERE token_id = 1").Scan(&kept)
	b.attendu("admin log kept", kept, "done 2")
	b.attendu("admin log without guild", b.fightsOf(guilde), "1")
	b.attendu("both are public", b.readable("", 2), "2 1")
}

// TestMigrationDepuisV2 : deux logs déjà attribués, reconvertis pour lire la
// guilde portée ; l'un en porte une autre, et va à sa seule guilde.
func TestMigrationDepuisV2(t *testing.T) {
	ctx, adresse, dossier := context.Background(), baseVide(t), t.TempDir()
	c, err := pgx.Connect(ctx, adresse)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	requetes := []string{"CREATE TABLE migrations (version integer PRIMARY KEY, faite_le timestamptz NOT NULL DEFAULT now())", migrations[0], migrations[1],
		"INSERT INTO migrations (version) VALUES (1), (2)",
		"INSERT INTO comptes (gw2_id, nom, verifie_le, courriel, preuve, coffre) VALUES ('ID-1', 'Un.1111', now(), 'un@exemple.test', 'x', 'y')",
		"INSERT INTO compte_guildes VALUES (1, '" + guilde + "')",
		"INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le) VALUES ('mot_de_passe', 1, 'S', '{envoi,lecture,gestion}', '" + hashSecret("site") + "', now() + interval '20 days')",
		"INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le) VALUES ('appareil', 1, 'P', '{envoi}', '" + hashSecret("pc") + "', now() + interval '180 days')",
		"INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le) VALUES ('appareil', 1, 'Q', '{envoi}', '" + hashSecret("pc2") + "', now() + interval '3 days')"}
	os.MkdirAll(filepath.Join(dossier, "logs"), 0o700)
	for i, portee := range []string{guilde, ailleurs} {
		n := fmt.Sprint(i + 1)
		os.WriteFile(filepath.Join(dossier, "logs", n+".evtc"), []byte("EVTC"+jour(i+1, "Un.1111@"+portee)), 0o600)
		requetes = append(requetes, `INSERT INTO combats (boss_id, boss_nom, resultat, cm, cm_legendaire, echelle, debut, duree_ms, cibles, comptes, log_id)
			VALUES (7, 'Boss', 'down', true, false, 97, '2026-01-0`+n+` 20:00:00+00', 9000, '[]', 'Un.1111', `+n+`)`,
			"INSERT INTO logs (sha256, chemin, taille, jeton_id, etat, combat_id) VALUES ('"+strings.Repeat(n, 64)+"', 'logs/"+n+".evtc', 1, 2, 'termine', "+n+")",
			"INSERT INTO log_guildes VALUES ("+n+", '"+guilde+"')")
	}
	for _, requete := range requetes {
		if _, err := c.Exec(ctx, requete); err != nil {
			t.Fatalf("%v : %.60s", err, requete)
		}
	}
	b := monterComptes(t, func(conf *Config) { conf.DatabaseURL, conf.DataDir = adresse, dossier })
	_, v := b.appel("GET", "/api/account", "site", nil)
	b.attendu("compte vérifié gardé", fmt.Sprint(v["verified"], v["email"], v["vault"]), "trueun@exemple.testtrue")
	jours := func(nom string) (n float64) {
		b.base.QueryRow(ctx, "SELECT round(extract(epoch FROM expires_at - now()) / 86400)::float8 FROM tokens WHERE name = $1", nom).Scan(&n)
		return
	}
	b.attendu("fin des accès", fmt.Sprint(jours("S"), jours("P"), jours("Q")), "20 30 3")
	b.attendu("avant la conversion", b.fightsOf(guilde), "")
	b.vider()
	b.attendu("après la conversion", b.fightsOf(guilde), "2 1")
	_, v = b.appel("GET", "/api/fights", b.jeton, nil)
	b.attendu("aucun combat en double", v["total"], 2)
	b.attendu("PC toujours associé", b.demander("GET", "/api/logs/1", "pc", nil), 200)
}

func TestPreuves(t *testing.T) {
	p, ctx := newProofHasher(), context.Background()
	bonne, _ := lirePreuve(preuveDe("a"))
	autre, _ := lirePreuve(preuveDe("b"))
	e, err := p.empreindre(ctx, bonne)
	e2, _ := p.empreindre(ctx, bonne)
	if err != nil || e == e2 {
		t.Error("sel non aléatoire")
	}
	for quoi, cas := range map[string]struct {
		preuve []byte
		connue string
		voulu  bool
	}{"bonne": {bonne, e, true}, "mauvaise": {autre, e, false}, "adresse inconnue": {bonne, "", false}} {
		if ok, err := p.verifier(ctx, cas.preuve, cas.connue); ok != cas.voulu || err != nil {
			t.Errorf("%s : %v %v", quoi, ok, err)
		}
	}
	if _, err := p.verifier(ctx, bonne, "abc"); err == nil {
		t.Error("empreinte illisible acceptée")
	}
	// Places prises : la demande abandonnée n'attend pas sans fin.
	for range calculsSimultanes {
		p.places <- struct{}{}
	}
	court, annuler := context.WithTimeout(ctx, 20*time.Millisecond)
	defer annuler()
	if _, err := p.verifier(court, bonne, e); err == nil {
		t.Error("calcul lancé sans place libre")
	}
	for _, faux := range []string{"", "AAAA", preuveDe("a") + "=", preuveDe("a")[:42]} {
		if _, ok := lirePreuve(faux); ok {
			t.Errorf("preuve acceptée : %q", faux)
		}
	}
}

// TestMigrationFromV4: key sessions end but keep their logs; the other tokens
// keep their rights, without the old « lecture » scope.
func TestMigrationFromV4(t *testing.T) {
	ctx, adresse := context.Background(), baseVide(t)
	c, err := pgx.Connect(ctx, adresse)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	requetes := append([]string{"CREATE TABLE migrations (version integer PRIMARY KEY, faite_le timestamptz NOT NULL DEFAULT now())"}, migrations[:4]...)
	requetes = append(requetes, "INSERT INTO migrations (version) VALUES (1), (2), (3), (4)",
		"INSERT INTO comptes (gw2_id, nom, verifie_le, courriel, preuve) VALUES ('ID-1', 'Un.1111', now(), 'un@exemple.test', 'x')",
		"INSERT INTO compte_guildes VALUES (1, '"+guilde+"')")
	for _, j := range []struct{ genre, portees string }{{"cle", "lecture"}, {"mot_de_passe", "lecture,envoi,gestion"}, {"appareil", "envoi"}} {
		requetes = append(requetes, "INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le) VALUES ('"+j.genre+"', 1, 'J', '{"+j.portees+"}', '"+hashSecret(j.genre)+"', now() + interval '1 day')")
	}
	requetes = append(requetes, "INSERT INTO logs (sha256, chemin, taille, jeton_id, etat) VALUES ('x', 'logs/x.evtc', 1, 1, 'echec')")
	for _, requete := range requetes {
		if _, err := c.Exec(ctx, requete); err != nil {
			t.Fatalf("%v : %.60s", err, requete)
		}
	}
	b := monterComptes(t, func(conf *Config) { conf.DatabaseURL = adresse })
	b.attendu("scopes", b.scan("SELECT string_agg(kind || array_to_string(scopes, ',', '') || (revoked_at IS NOT NULL), ' ' ORDER BY id) FROM tokens WHERE account_id = 1"),
		"api_keytrue passwordupload,managefalse deviceuploadfalse")
	b.attendu("log kept", b.scan("SELECT token_id::text FROM logs"), "1")
	for route, wanted := range map[string][3]string{ // key, password, device
		"GET /api/fights":    {"200", "200", "200"},
		"GET /api/account":   {"401 invalid_token", "200", "403 insufficient_scope"},
		"GET /api/tokens":    {"401 invalid_token", "200", "403 insufficient_scope"},
		"GET /api/vault":     {"401 invalid_token", "404 vault_empty", "403 insufficient_scope"},
		"POST /api/pairings": {"401 invalid_token", "201", "403 insufficient_scope"},
		"POST /api/logs":     {"401 invalid_token", "422 invalid_log", "422 invalid_log"},
	} {
		m, chemin, _ := strings.Cut(route, " ")
		for i, jeton := range []string{"cle", "mot_de_passe", "appareil"} {
			code, v := b.appel(m, chemin, jeton, nil)
			got := fmt.Sprint(code)
			if code >= 400 && v["code"] != nil {
				got += fmt.Sprint(" ", v["code"])
			}
			b.attendu(route+" "+jeton, got, wanted[i])
		}
	}
}

// TestMigrationFromV6: the values exposed by the API become English, and nobody
// loses an access nor a pending link. The old rows are written with the old names.
func TestMigrationFromV6(t *testing.T) {
	ctx, adresse := context.Background(), baseVide(t)
	c, err := pgx.Connect(ctx, adresse)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	requetes := append([]string{"CREATE TABLE migrations (version integer PRIMARY KEY, faite_le timestamptz NOT NULL DEFAULT now())"}, migrations[:6]...)
	requetes = append(requetes, "INSERT INTO migrations (version) SELECT generate_series(1, 6)",
		"INSERT INTO comptes (gw2_id, nom, verifie_le, courriel, preuve) VALUES ('ID-1', 'Un.1111', now(), 'un@exemple.test', 'x')",
		"INSERT INTO comptes (gw2_id, nom, verifie_le) VALUES ('ID-2', 'Deux.2222', now())",
		"INSERT INTO compte_guildes VALUES (1, '"+guilde+"')",
		"INSERT INTO liens VALUES (1, '"+hashSecret("reset")+"', 'reinitialisation', 'un@exemple.test', now() + interval '1 hour')",
		"INSERT INTO liens VALUES (2, '"+hashSecret("signup")+"', 'creation', 'deux@exemple.test', now() + interval '1 hour')",
		"INSERT INTO jetons (genre, nom, portees, empreinte, revoque_le) VALUES ('admin', 'A', '{envoi}', 'a', now())")
	for _, j := range []struct{ genre, portees, revoque string }{{"cle", "", "now()"}, {"mot_de_passe", "envoi,gestion", "NULL"}, {"appareil", "envoi", "NULL"}, {"appareil", "envoi", "now()"}} {
		requetes = append(requetes, "INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le, revoque_le) VALUES ('"+j.genre+"', 1, 'J', '{"+j.portees+"}', '"+
			hashSecret(j.genre+j.revoque)+"', now() + interval '1 day', "+j.revoque+")")
	}
	for _, requete := range requetes {
		if _, err := c.Exec(ctx, requete); err != nil {
			t.Fatalf("%v : %.60s", err, requete)
		}
	}
	b := monterComptes(t, func(conf *Config) { conf.DatabaseURL = adresse })
	b.attendu("tokens", b.scan("SELECT string_agg(concat_ws(' ', kind, scopes::text, revoked_at IS NOT NULL), ', ' ORDER BY id) FROM tokens WHERE name IN ('A', 'J')"),
		"admin {upload} t, api_key {} t, password {upload,manage} f, device {upload} f, device {upload} t")
	b.attendu("links", b.scan("SELECT string_agg(purpose, ' ' ORDER BY account_id) FROM email_links"), "password_reset signup")
	b.attendu("migrated once", b.scan("SELECT max(version)::text FROM migrations"), fmt.Sprint(len(migrations)))

	const site, pc = "mot_de_passeNULL", "appareilNULL"
	_, v := b.appel("GET", "/api/account", site, nil)
	b.attendu("session kept", fmt.Sprint(v["account_name"], v["login_method"]), "Un.1111password")
	b.attendu("device kept", b.demander("POST", "/api/logs", pc, nil), "422 invalid_log")
	b.attendu("device still limited", b.demander("GET", "/api/account", pc, nil), "403 insufficient_scope")
	b.attendu("revoked device", b.demander("POST", "/api/logs", "appareilnow()", nil), "401 invalid_token")
	_, v = b.poster("/api/email-links/preview", "", map[string]string{"token": "reset"})
	b.attendu("preview", v["purpose"], "password_reset")
	for link, name := range map[string]string{"signup": "Deux.2222", "reset": "Un.1111"} {
		code, v := b.poster("/api/email-links/confirm", "", map[string]string{"token": link, "password_proof": preuveDe("mdp")})
		b.attendu("link "+link, fmt.Sprint(code, v["account_name"]), "201"+name)
	}

	// The constraints are back, with the new values only.
	for _, requete := range []string{"UPDATE tokens SET kind = 'appareil' WHERE kind = 'device'", "INSERT INTO email_links VALUES (1, 'z', 'creation', 'x', now())"} {
		if _, err := c.Exec(ctx, requete); err == nil || !strings.Contains(err.Error(), "_check") {
			t.Errorf("old value accepted: %v, %s", err, requete)
		}
	}
}

// TestMigrationFromV7: logs in every state, and fights with several targets, one or none.
func TestMigrationFromV7(t *testing.T) {
	ctx, adresse, dossier := context.Background(), baseVide(t), t.TempDir()
	c, err := pgx.Connect(ctx, adresse)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	for _, d := range []string{"logs", "json"} {
		if err := os.MkdirAll(filepath.Join(dossier, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// Elite Insights file kept since an older version: the details are computed from it on each request.
	if err := ecrireGzip(filepath.Join(dossier, "json", "old.json.gz"), []byte(jour(3, "Un.1111", "x.1"))); err != nil {
		t.Fatal(err)
	}
	requetes := append([]string{"CREATE TABLE migrations (version integer PRIMARY KEY, faite_le timestamptz NOT NULL DEFAULT now())"}, migrations[:7]...)
	requetes = append(requetes, "INSERT INTO migrations (version) SELECT generate_series(1, 7)",
		"INSERT INTO comptes (gw2_id, nom, verifie_le, courriel, preuve) VALUES ('ID-1', 'Un.1111', now(), 'un@exemple.test', 'x')",
		"INSERT INTO compte_guildes VALUES (1, '"+guilde+"')",
		"INSERT INTO jetons (genre, compte_id, nom, portees, empreinte, expire_le) VALUES ('password', 1, 'S', '{upload,manage}', '"+hashSecret("site")+"', now() + interval '1 day')")
	for i, targets := range []string{`[{"id": 7, "nom": "Boss « A »", "vie_restante": 40.5}, {"id": 8, "nom": "B", "vie_restante": 0}]`, `[{"id": 7, "nom": "Boss", "vie_restante": 12.34}]`, "[]"} {
		requetes = append(requetes, fmt.Sprintf(`INSERT INTO combats (boss_id, boss_nom, resultat, cm, cm_legendaire, echelle, debut, duree_ms, cibles, comptes, log_id)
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
		if err := os.WriteFile(filepath.Join(dossier, "logs", n+".evtc"), []byte("EVTC"+jour(i+1, "Un.1111")), 0o600); err != nil {
			t.Fatal(err)
		}
		requetes = append(requetes, "INSERT INTO logs (sha256, chemin, taille, jeton_id, etat, essais, bail_fin, erreur, combat_id, chemin_json) VALUES ('"+strings.Repeat(n, 64)+"', 'logs/"+n+".evtc', 1, 1, "+l+")",
			"INSERT INTO envois VALUES ("+n+", 1, 'Un.1111', '{"+guilde+"}', '"+guilde+"')")
	}
	for _, requete := range requetes {
		if _, err := c.Exec(ctx, requete); err != nil {
			t.Fatalf("%v : %.60s", err, requete)
		}
	}
	b := monterComptes(t, func(conf *Config) { conf.DatabaseURL, conf.DataDir = adresse, dossier })
	states := func() string {
		s := []string{}
		for i := range 7 {
			_, v := b.appel("GET", fmt.Sprint("/api/logs/", i+1), "site", nil)
			s = append(s, fmt.Sprint(v["status"], v["attempts"]))
		}
		return strings.Join(s, " ")
	}
	b.attendu("states", states(), "pending0 processing1 done1 done1 done1 failed3 processing1")
	_, v := b.appel("GET", "/api/logs/6", "site", nil)
	b.attendu("old error text kept", v["error"], "ancienne phrase")
	_, v = b.appel("GET", "/api/logs/3", "site", nil)
	b.attendu("fight of a log", v["fight_id"], 1)
	for id, wanted := range map[int]string{
		1: "[map[health_left:40.5 id:7 name:Boss « A »] map[health_left:0 id:8 name:B]]",
		2: "[map[health_left:12.34 id:7 name:Boss]]",
		3: "[]",
	} {
		_, v := b.appel("GET", fmt.Sprint("/api/fights/", id), "site", nil)
		b.attendu(fmt.Sprint("targets of fight ", id), v["targets"], wanted)
	}
	code, v := b.appel("GET", "/api/fights/1/details", "site", nil)
	b.attendu("details of an old fight", fmt.Sprint(code, v["duration_ms"], len(v["players"].([]any))), "200 9000 2")

	// The waiting log and the one whose lease has expired are converted; the live lease is respected.
	b.vider()
	b.attendu("states after conversion", states(), "done1 done2 done1 done1 done1 failed3 processing1")

	b.attendu("default state", b.scan("INSERT INTO logs (sha256, path, size_bytes, token_id) VALUES ('x', 'x', 1, 1) RETURNING status"), "pending")
	b.attendu("index", b.scan("SELECT (indexdef LIKE '%pending%processing%')::text FROM pg_indexes WHERE indexname = 'logs_queue'"), "true")
	for _, old := range []string{"en_attente", "en_cours", "termine", "echec"} {
		if _, err := c.Exec(ctx, "UPDATE logs SET status = $1 WHERE id = 1", old); err == nil || !strings.Contains(err.Error(), "logs_status_check") {
			t.Errorf("old value accepted: %v, %s", err, old)
		}
	}
}

// TestMigrationFromV8: every name of the database becomes English. All the tables hold
// data, which stays as it is, and a new database ends up with the very same schema.
func TestMigrationFromV8(t *testing.T) {
	ctx, dossier := context.Background(), t.TempDir()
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
		base, err := openDatabase(ctx, address, dossier)
		if err != nil {
			t.Fatal(err)
		}
		base.Close()
	}

	old := baseVide(t)
	c := open(old)
	requetes := append([]string{"CREATE TABLE migrations (version integer PRIMARY KEY, faite_le timestamptz NOT NULL DEFAULT now())"}, migrations[:8]...)
	requetes = append(requetes, "INSERT INTO migrations (version) SELECT generate_series(1, 8)",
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
	for _, requete := range requetes {
		if _, err := c.Exec(ctx, requete); err != nil {
			t.Fatalf("%v : %.60s", err, requete)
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
	for _, table := range oldTables {
		condition := ""
		if table == "migrations" {
			condition = " WHERE version <= 8"
		}
		if after := content(renamed[table], condition); after != before[table] {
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
	recent := baseVide(t)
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
