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

// SMTPConfig sets up the sending of mails. Without a host, it is disabled.
type SMTPConfig struct {
	Site       string // public address of the site, for the links
	Host       string
	Port       int
	User       string
	Password   string
	Sender     *mail.Address
	DisableTLS bool           // local test server only
	roots      *x509.CertPool // nil: those of the system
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

func readSMTPConfig(port int) (c SMTPConfig, err error) {
	c = SMTPConfig{Site: strings.TrimRight(os.Getenv("SITE_URL"), "/"), Host: os.Getenv("SMTP_HOST"), Port: port,
		User: os.Getenv("SMTP_USER"), Password: os.Getenv("SMTP_PASSWORD"),
		DisableTLS: os.Getenv("SMTP_DISABLE_TLS") == "true"}
	if c.Host == "" {
		return
	}
	if _, err = siteOrigin(c.Site); err != nil {
		return c, err
	}
	if c.Sender, err = mail.ParseAddress(os.Getenv("SMTP_FROM")); err != nil {
		return c, errors.New("SMTP_FROM : adresse mail attendue")
	}
	if f := os.Getenv("SMTP_PASSWORD_FILE"); f != "" {
		content, err := os.ReadFile(f)
		if err != nil {
			return c, fmt.Errorf("SMTP_PASSWORD_FILE : %w", err)
		}
		c.Password = strings.TrimSpace(string(content))
	}
	if (c.User == "") != (c.Password == "") {
		return c, errors.New("SMTP_USER et le mot de passe vont ensemble")
	}
	if c.DisableTLS && c.User != "" {
		return c, errors.New("SMTP_DISABLE_TLS : jamais avec un mot de passe")
	}
	return
}

const (
	mailTimeout        = 30 * time.Second
	maxPendingMails    = 50
	maxConcurrentSends = 4
	portTLSDirect      = 465
)

// mailer sends mails in the background, a bounded number at a time.
type mailer struct {
	config          SMTPConfig
	places, sending chan struct{}
	running         sync.WaitGroup
}

func newMailer(c SMTPConfig) *mailer {
	return &mailer{config: c, places: make(chan struct{}, maxPendingMails), sending: make(chan struct{}, maxConcurrentSends)}
}

func (f *mailer) enabled() bool { return f.config.Host != "" }

// Wait lets the sends already started finish, when the server stops.
func (f *mailer) Wait() { f.running.Wait() }

// enqueue returns false if too many mails are already waiting. Otherwise the task no
// longer depends on the request that created it.
func (f *mailer) enqueue(task func(context.Context)) bool {
	select {
	case f.places <- struct{}{}:
	default:
		return false
	}
	f.running.Go(func() {
		defer func() { <-f.places }()
		f.sending <- struct{}{}
		defer func() { <-f.sending }()
		ctx, cancel := context.WithTimeout(context.Background(), mailTimeout)
		defer cancel()
		task(ctx)
	})
	return true
}

// send hands a mail to the SMTP server. The returned error may be logged:
// the server's reply, which often quotes the address, is reduced to its code.
func (f *mailer) send(ctx context.Context, email string, m mailMessage) error {
	step, err := f.deliver(ctx, email, m)
	var reply *textproto.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &reply):
		return fmt.Errorf("mail server, %s: code %d", step, reply.Code)
	case ctx.Err() != nil:
		return fmt.Errorf("mail server, %s: timed out", step)
	}
	return fmt.Errorf("mail server, %s: %w", step, err)
}

func (f *mailer) deliver(ctx context.Context, email string, m mailMessage) (step string, err error) {
	c := f.config
	step = "connect"
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(c.Host, strconv.Itoa(c.Port)))
	if err != nil {
		return
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	if c.DisableTLS && !isLocalAddress(conn.RemoteAddr()) {
		return step, errors.New("sending without TLS refused outside the local network")
	}
	tlsConfig := &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12, RootCAs: c.roots}
	if !c.DisableTLS && c.Port == portTLSDirect {
		conn = tls.Client(conn, tlsConfig)
	}
	s, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		return
	}
	if u, _ := url.Parse(c.Site); u != nil {
		if err = s.Hello(u.Hostname()); err != nil {
			return
		}
	}
	if !c.DisableTLS && c.Port != portTLSDirect {
		step = "STARTTLS" // a server that does not offer it is refused
		if err = s.StartTLS(tlsConfig); err != nil {
			return
		}
	}
	if c.User != "" {
		step = "authentication"
		if err = s.Auth(smtp.PlainAuth("", c.User, c.Password, c.Host)); err != nil {
			return
		}
	}
	step = "send"
	if err = s.Mail(c.Sender.Address); err != nil {
		return
	}
	if err = s.Rcpt(email); err != nil {
		return
	}
	d, err := s.Data()
	if err != nil {
		return
	}
	if _, err = d.Write(c.compose(email, m)); err != nil {
		return
	}
	if err = d.Close(); err != nil {
		return
	}
	s.Quit() // the mail is already accepted
	return
}

func isLocalAddress(a net.Addr) bool {
	ip, err := netip.ParseAddrPort(a.String())
	addr := ip.Addr().Unmap()
	return err == nil && (addr.IsLoopback() || addr.IsPrivate())
}

type mailMessage struct{ subject, text string }

// compose writes the mail as plain text. The address has passed emailFormat, which
// refuses any line break; the other headers do not come from the player.
func (c SMTPConfig) compose(email string, m mailMessage) []byte {
	_, domain, _ := strings.Cut(c.Sender.Address, "@")
	var b bytes.Buffer
	for _, e := range [][2]string{
		{"From", c.Sender.String()}, {"To", "<" + email + ">"}, {"Subject", mime.QEncoding.Encode("utf-8", m.subject)},
		{"Date", time.Now().Format(time.RFC1123Z)}, {"Message-ID", "<" + newSecret("") + "@" + domain + ">"},
		{"Auto-Submitted", "auto-generated"}, {"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"}, {"Content-Transfer-Encoding", "quoted-printable"},
	} {
		b.WriteString(e[0] + ": " + e[1] + "\r\n")
	}
	b.WriteString("\r\n")
	q := quotedprintable.NewWriter(&b)
	q.Write([]byte(strings.ReplaceAll(m.text, "\n", "\r\n")))
	q.Close()
	return b.Bytes()
}

// displayName prepares the GW2 account name for the text of a mail.
func displayName(name *string) string {
	if name == nil {
		return "(nom inconnu)"
	}
	return strings.Map(func(c rune) rune {
		if !unicode.IsPrint(c) {
			return -1
		}
		return c
	}, *name)
}

const signature = "\n\nCe mail est envoyé automatiquement, inutile d'y répondre.\n"

func signupMessage(link string, name *string) mailMessage {
	return mailMessage{"Confirmez votre adresse mail", `Bonjour,

Le compte Guild Wars 2 ` + displayName(name) + ` demande à utiliser cette adresse mail sur notre site.

Si c'est bien vous, ouvrez ce lien pour choisir votre mot de passe :

` + link + `

Le lien marche une seule fois, pendant 24 heures.

Si ce compte n'est pas le vôtre, n'ouvrez pas le lien et ignorez ce mail : rien ne sera créé.` + signature}
}

func emailTakenMessage(site string) mailMessage {
	return mailMessage{"Vous avez déjà un compte", `Bonjour,

Quelqu'un vient de demander un compte sur notre site avec cette adresse mail, mais elle sert déjà à un compte.

Si c'est vous, connectez-vous avec votre mot de passe. Vous l'avez oublié ? Choisissez « Mot de passe oublié » sur cette page :

` + site + `/compte/

Si ce n'est pas vous, vous n'avez rien à faire : votre compte n'a pas changé.` + signature}
}

func passwordResetMessage(link string, name *string) mailMessage {
	return mailMessage{"Choisissez un nouveau mot de passe", `Bonjour,

Un nouveau mot de passe a été demandé pour votre compte sur notre site (compte Guild Wars 2 ` + displayName(name) + `).

Pour le choisir, ouvrez ce lien :

` + link + `

Le lien marche une seule fois, pendant 1 heure.

Si votre clé API était gardée sur notre serveur, elle sera effacée : il faudra la saisir de nouveau.

Si vous n'avez rien demandé, ignorez ce mail : votre mot de passe ne change pas.` + signature}
}
