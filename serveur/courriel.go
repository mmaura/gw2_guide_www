package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/netip"
	"net/smtp"
	"net/textproto"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// ConfigSMTP règle l'envoi des mails. Sans hôte, il est fermé.
type ConfigSMTP struct {
	Site        string // adresse publique du site, pour les liens
	Hote        string
	Port        int
	Utilisateur string
	MDP         string
	Expediteur  *mail.Address
	SansTLS     bool           // serveur local de test seulement
	racines     *x509.CertPool // nulles : celles du système
}

// siteOrigin checks SITE_URL and returns its origin, written as browsers do:
// in lower case, without the default port.
func siteOrigin(site string) (string, error) {
	u, err := url.Parse(site)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")) {
		return "", errors.New("SITE_URL : adresse https du site attendue, comme https://gw2.example.org")
	}
	host := strings.ToLower(u.Host)
	return u.Scheme + "://" + strings.TrimSuffix(host, map[string]string{"https": ":443", "http": ":80"}[u.Scheme]), nil
}

func lireConfigSMTP(port int) (c ConfigSMTP, err error) {
	c = ConfigSMTP{Site: strings.TrimRight(os.Getenv("SITE_URL"), "/"), Hote: os.Getenv("SMTP_HOST"), Port: port,
		Utilisateur: os.Getenv("SMTP_USER"), MDP: os.Getenv("SMTP_PASSWORD"),
		SansTLS: os.Getenv("SMTP_DISABLE_TLS") == "true"}
	if c.Hote == "" {
		return
	}
	if _, err = siteOrigin(c.Site); err != nil {
		return c, err
	}
	if c.Expediteur, err = mail.ParseAddress(os.Getenv("SMTP_FROM")); err != nil {
		return c, errors.New("SMTP_FROM : adresse mail attendue")
	}
	if f := os.Getenv("SMTP_PASSWORD_FILE"); f != "" {
		contenu, err := os.ReadFile(f)
		if err != nil {
			return c, fmt.Errorf("SMTP_PASSWORD_FILE : %w", err)
		}
		c.MDP = strings.TrimSpace(string(contenu))
	}
	if (c.Utilisateur == "") != (c.MDP == "") {
		return c, errors.New("SMTP_USER et le mot de passe vont ensemble")
	}
	if c.SansTLS && c.Utilisateur != "" {
		return c, errors.New("SMTP_DISABLE_TLS : jamais avec un mot de passe")
	}
	return
}

const (
	delaiMail       = 30 * time.Second
	mailsEnAttente  = 50
	mailsSimultanes = 4
	portTLSDirect   = 465
)

// facteur envoie les mails en arrière-plan, un nombre borné à la fois.
type facteur struct {
	config         ConfigSMTP
	places, envois chan struct{}
	attente        sync.WaitGroup
}

func nouveauFacteur(c ConfigSMTP) *facteur {
	return &facteur{config: c, places: make(chan struct{}, mailsEnAttente), envois: make(chan struct{}, mailsSimultanes)}
}

func (f *facteur) ouvert() bool { return f.config.Hote != "" }

// Attendre laisse finir les envois commencés, à l'arrêt du serveur.
func (f *facteur) Attendre() { f.attente.Wait() }

// confier rend faux si trop de mails attendent déjà. Sinon, la tâche ne dépend
// plus de la demande qui l'a créée.
func (f *facteur) confier(tache func(context.Context)) bool {
	select {
	case f.places <- struct{}{}:
	default:
		return false
	}
	f.attente.Go(func() {
		defer func() { <-f.places }()
		f.envois <- struct{}{}
		defer func() { <-f.envois }()
		ctx, annuler := context.WithTimeout(context.Background(), delaiMail)
		defer annuler()
		tache(ctx)
	})
	return true
}

// envoyer remet un mail au serveur SMTP. L'erreur rendue peut être journalisée :
// la réponse du serveur, qui cite souvent l'adresse, est réduite à son code.
func (f *facteur) envoyer(ctx context.Context, courriel string, m message) error {
	etape, err := f.remettre(ctx, courriel, m)
	var reponse *textproto.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &reponse):
		return fmt.Errorf("serveur de mails, %s : code %d", etape, reponse.Code)
	case ctx.Err() != nil:
		return fmt.Errorf("serveur de mails, %s : délai dépassé", etape)
	}
	return fmt.Errorf("serveur de mails, %s : %w", etape, err)
}

func (f *facteur) remettre(ctx context.Context, courriel string, m message) (etape string, err error) {
	c := f.config
	etape = "connexion"
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(c.Hote, strconv.Itoa(c.Port)))
	if err != nil {
		return
	}
	defer conn.Close()
	fin, _ := ctx.Deadline()
	conn.SetDeadline(fin)
	if c.SansTLS && !adresseLocale(conn.RemoteAddr()) {
		return etape, errors.New("envoi sans TLS refusé hors du réseau local")
	}
	reglages := &tls.Config{ServerName: c.Hote, MinVersion: tls.VersionTLS12, RootCAs: c.racines}
	if !c.SansTLS && c.Port == portTLSDirect {
		conn = tls.Client(conn, reglages)
	}
	s, err := smtp.NewClient(conn, c.Hote)
	if err != nil {
		return
	}
	if u, _ := url.Parse(c.Site); u != nil {
		if err = s.Hello(u.Hostname()); err != nil {
			return
		}
	}
	if !c.SansTLS && c.Port != portTLSDirect {
		etape = "STARTTLS" // un serveur qui ne le propose pas est refusé
		if err = s.StartTLS(reglages); err != nil {
			return
		}
	}
	if c.Utilisateur != "" {
		etape = "identification"
		if err = s.Auth(smtp.PlainAuth("", c.Utilisateur, c.MDP, c.Hote)); err != nil {
			return
		}
	}
	etape = "envoi"
	if err = s.Mail(c.Expediteur.Address); err != nil {
		return
	}
	if err = s.Rcpt(courriel); err != nil {
		return
	}
	d, err := s.Data()
	if err != nil {
		return
	}
	if _, err = d.Write(c.composer(courriel, m)); err != nil {
		return
	}
	if err = d.Close(); err != nil {
		return
	}
	s.Quit() // le mail est déjà accepté
	return
}

func adresseLocale(a net.Addr) bool {
	ip, err := netip.ParseAddrPort(a.String())
	adresse := ip.Addr().Unmap()
	return err == nil && (adresse.IsLoopback() || adresse.IsPrivate())
}

type message struct{ sujet, texte string }

// composer écrit le mail en texte brut. L'adresse a passé formatCourriel, qui
// refuse tout saut de ligne ; le reste des en-têtes ne vient pas du joueur.
func (c ConfigSMTP) composer(courriel string, m message) []byte {
	_, domaine, _ := strings.Cut(c.Expediteur.Address, "@")
	var b bytes.Buffer
	for _, e := range [][2]string{
		{"From", c.Expediteur.String()}, {"To", "<" + courriel + ">"}, {"Subject", mime.QEncoding.Encode("utf-8", m.sujet)},
		{"Date", time.Now().Format(time.RFC1123Z)}, {"Message-ID", "<" + secret("") + "@" + domaine + ">"},
		{"Auto-Submitted", "auto-generated"}, {"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"}, {"Content-Transfer-Encoding", "quoted-printable"},
	} {
		b.WriteString(e[0] + ": " + e[1] + "\r\n")
	}
	b.WriteString("\r\n")
	q := quotedprintable.NewWriter(&b)
	q.Write([]byte(strings.ReplaceAll(m.texte, "\n", "\r\n")))
	q.Close()
	return b.Bytes()
}

// nomAffiche prépare le nom de compte GW2 pour le texte d'un mail.
func nomAffiche(nom *string) string {
	if nom == nil {
		return "(nom inconnu)"
	}
	return strings.Map(func(c rune) rune {
		if !unicode.IsPrint(c) {
			return -1
		}
		return c
	}, *nom)
}

const signature = "\n\nCe mail est envoyé automatiquement, inutile d'y répondre.\n"

func messageCreation(lien string, nom *string) message {
	return message{"Confirmez votre adresse mail", `Bonjour,

Le compte Guild Wars 2 ` + nomAffiche(nom) + ` demande à utiliser cette adresse mail sur notre site.

Si c'est bien vous, ouvrez ce lien pour choisir votre mot de passe :

` + lien + `

Le lien marche une seule fois, pendant 24 heures.

Si ce compte n'est pas le vôtre, n'ouvrez pas le lien et ignorez ce mail : rien ne sera créé.` + signature}
}

func messagePris(site string) message {
	return message{"Vous avez déjà un compte", `Bonjour,

Quelqu'un vient de demander un compte sur notre site avec cette adresse mail, mais elle sert déjà à un compte.

Si c'est vous, connectez-vous avec votre mot de passe. Vous l'avez oublié ? Choisissez « Mot de passe oublié » sur cette page :

` + site + `/compte/

Si ce n'est pas vous, vous n'avez rien à faire : votre compte n'a pas changé.` + signature}
}

func messageOubli(lien string, nom *string) message {
	return message{"Choisissez un nouveau mot de passe", `Bonjour,

Un nouveau mot de passe a été demandé pour votre compte sur notre site (compte Guild Wars 2 ` + nomAffiche(nom) + `).

Pour le choisir, ouvrez ce lien :

` + lien + `

Le lien marche une seule fois, pendant 1 heure.

Si votre clé API était gardée sur notre serveur, elle sera effacée : il faudra la saisir de nouveau.

Si vous n'avez rien demandé, ignorez ce mail : votre mot de passe ne change pas.` + signature}
}
