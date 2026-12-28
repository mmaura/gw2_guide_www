package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
)

// Convertisseur traite la file d'attente, un log à la fois par exemplaire du
// serveur : Elite Insights utilise déjà plusieurs cœurs et beaucoup de mémoire.
//
// Chaque log pris l'est avec un bail court, renouvelé pendant la conversion. Si
// l'exemplaire s'arrête brutalement, le bail expire et un autre reprend le log.
type Converter struct {
	base   *Database
	config Config
	reveil chan struct{}
}

func newConverter(b *Database, c Config) *Converter {
	return &Converter{b, c, make(chan struct{}, 1)}
}

// Reveiller signale un nouveau log, sans jamais bloquer.
func (c *Converter) Wake() {
	select {
	case c.reveil <- struct{}{}:
	default:
	}
}

// erreurDefinitive : recommencer donnerait le même résultat.
type erreurDefinitive struct{ error }

type travail struct {
	id                int64
	sha, chemin, bail string
	essais            int
}

var errBailPerdu = errors.New("log repris par un autre exemplaire")

// Nettoyer efface les fichiers temporaires laissés par un arrêt brutal, sans
// toucher à ceux, récents, d'un autre exemplaire du serveur.
func (c *Converter) CleanUp() error {
	d := c.base.absolutePath("tmp")
	entrees, err := os.ReadDir(d)
	for _, e := range entrees {
		if i, errInfo := e.Info(); errInfo == nil && time.Since(i.ModTime()) > time.Hour+2*c.config.EITimeout {
			err = errors.Join(err, os.RemoveAll(filepath.Join(d, e.Name())))
		}
	}
	return err
}

// Tourner traite la file jusqu'à l'arrêt du serveur.
func (c *Converter) Run(ctx context.Context) {
	// Relit la base de temps en temps : essais différés, baux expirés, logs
	// reçus par un autre exemplaire ou relancés en ligne de commande.
	tic := time.NewTicker(5 * time.Second)
	defer tic.Stop()
	for ctx.Err() == nil {
		t, err := c.prendre(ctx)
		if err == nil {
			c.traiter(ctx, t)
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
			slog.Error("file d'attente", "erreur", err)
		}
		select {
		case <-ctx.Done():
		case <-c.reveil:
		case <-tic.C:
		}
	}
}

func (c *Converter) prendre(ctx context.Context) (t travail, err error) {
	// Un log interrompu à chaque essai fait sans doute tomber le serveur.
	if _, err = c.base.Exec(ctx, `UPDATE logs SET status = $1, error = 'conversion interrompue', lease = NULL, lease_expires_at = NULL
		WHERE status = $2 AND lease_expires_at < now() AND attempts >= $3`, statusFailed, statusProcessing, c.config.MaxAttempts); err != nil {
		return
	}
	t.bail = newSecret("")
	// Each account in turn, the one served longest ago first; within an account,
	// in order of arrival. The turns are in the base and chosen one at a time, so
	// they hold for all the instances of the server.
	err = pgx.BeginFunc(ctx, c.base, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", turnLock); err != nil {
			return err
		}
		var account int64
		if err := tx.QueryRow(ctx, `SELECT l.id, coalesce(t.account_id, 0) FROM logs l JOIN tokens t ON t.id = l.token_id
			LEFT JOIN conversion_turns c ON c.account_id = coalesce(t.account_id, 0)
			WHERE (l.status = $1 AND l.next_attempt_at <= now()) OR (l.status = $2 AND l.lease_expires_at < now())
			ORDER BY c.turn NULLS FIRST, l.id LIMIT 1 FOR UPDATE OF l SKIP LOCKED`, statusPending, statusProcessing).Scan(&t.id, &account); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO conversion_turns (account_id, turn) VALUES ($1, nextval('conversion_turn_seq'))
			ON CONFLICT (account_id) DO UPDATE SET turn = excluded.turn`, account); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `UPDATE logs SET status = $1, attempts = attempts + 1, lease = $2, lease_expires_at = now() + $3::bigint * interval '1 millisecond'
			WHERE id = $4 RETURNING sha256, path, attempts`,
			statusProcessing, t.bail, c.config.Lease.Milliseconds(), t.id).Scan(&t.sha, &t.chemin, &t.essais)
	})
	return
}

// tenir renouvelle le bail et interrompt la conversion s'il est perdu.
func (c *Converter) tenir(ctx context.Context, t travail, abandonner context.CancelCauseFunc) {
	tic := time.NewTicker(c.config.Lease / 3)
	defer tic.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tic.C:
			r, err := c.base.Exec(ctx, `UPDATE logs SET lease_expires_at = now() + $1::bigint * interval '1 millisecond'
				WHERE id = $2 AND lease = $3`, c.config.Lease.Milliseconds(), t.id, t.bail)
			if err == nil && r.RowsAffected() == 0 {
				abandonner(errBailPerdu)
				return
			}
		}
	}
}

func (c *Converter) traiter(ctx context.Context, t travail) {
	debut := time.Now()
	ctxBail, abandonner := context.WithCancelCause(ctx)
	go c.tenir(ctxBail, t, abandonner)
	err := c.convertir(ctxBail, t)
	perdu := errors.Is(err, errBailPerdu) || err != nil && errors.Is(context.Cause(ctxBail), errBailPerdu)
	abandonner(nil)
	duree := time.Since(debut).Milliseconds()
	if err == nil {
		slog.Info("log converti", "log", t.id, "duree_ms", duree)
		return
	}
	if perdu {
		slog.Warn("log laissé à un autre exemplaire", "log", t.id)
		return
	}

	// Écrit même pendant l'arrêt du serveur.
	ctxFin, annuler := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer annuler()
	liberer := func(etat, message string, attente time.Duration, rendu int) {
		if _, err := c.base.Exec(ctxFin, `UPDATE logs SET status = $1, error = $2, attempts = attempts - $3,
			next_attempt_at = now() + $4::bigint * interval '1 millisecond', lease = NULL, lease_expires_at = NULL
			WHERE id = $5 AND lease = $6`, etat, message, rendu, attente.Milliseconds(), t.id, t.bail); err != nil {
			slog.Error("état du log non enregistré", "log", t.id, "erreur", err)
		}
	}
	var definitive erreurDefinitive
	switch {
	case ctx.Err() != nil: // arrêt demandé : l'essai ne compte pas
		liberer(statusPending, "", 0, 1)
	case errors.As(err, &definitive) || t.essais >= c.config.MaxAttempts:
		slog.Warn("conversion abandonnée", "log", t.id, "essais", t.essais, "erreur", err)
		liberer(statusFailed, err.Error(), 0, 0)
	default:
		slog.Warn("conversion à refaire", "log", t.id, "essais", t.essais, "erreur", err)
		liberer(statusPending, err.Error(), c.config.RetryDelay*time.Duration(t.essais), 0)
	}
}

func (c *Converter) convertir(ctx context.Context, t travail) error {
	dossier, err := os.MkdirTemp(filepath.Join(c.base.folder, "tmp"), "travail-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dossier)

	brut, err := c.lancerEI(ctx, t, dossier)
	if err != nil {
		return err
	}
	resume, propre, err := resumer(brut)
	if err != nil {
		return erreurDefinitive{err}
	}
	provisoire := filepath.Join(dossier, "final.json.gz")
	if err := ecrireGzip(provisoire, propre); err != nil {
		return err
	}
	if err := c.base.moveIntoPlace(provisoire, jsonPath(t.sha)); err != nil {
		return err
	}
	return c.base.enregistrerCombat(ctx, t, resume, c.config.Tolerance)
}

// configEI : aucun envoi à dps.report ni à Wingman, et pas de rapport HTML,
// que rien ne sert encore. Le log d'origine permet de le produire plus tard.
const configEI = `SaveAtOut=false
OutLocation=%s
SaveOutHTML=false
SaveOutCSV=false
SaveOutJSON=true
IndentJSON=false
CompressRaw=false
SaveOutTrace=false
ParseCombatReplay=true
UploadToDPSReports=false
UploadToWingman=false
SendEmbedToWebhook=false
SendSimpleMessageToWebhook=false
`

func (c *Converter) lancerEI(ctx context.Context, t travail, dossier string) ([]byte, error) {
	sortie := filepath.Join(dossier, "sortie")
	if err := os.Mkdir(sortie, 0o700); err != nil {
		return nil, err
	}
	conf := filepath.Join(dossier, "ei.conf")
	if err := os.WriteFile(conf, fmt.Appendf(nil, configEI, sortie), 0o600); err != nil {
		return nil, err
	}
	// Copie : EI ne touche jamais au log conservé.
	entree := filepath.Join(dossier, "log"+filepath.Ext(t.chemin))
	if err := copier(c.base.absolutePath(t.chemin), entree); err != nil {
		return nil, err
	}

	ctxEI, annuler := context.WithTimeout(ctx, c.config.EITimeout)
	defer annuler()
	args := append(append([]string{}, c.config.EICommand[1:]...), "-c", conf, entree)
	cmd := exec.CommandContext(ctxEI, c.config.EICommand[0], args...)
	cmd.Dir = dossier
	// EI ne reçoit que l'utile : ni l'accès à la base, ni celui aux mails.
	for _, v := range os.Environ() {
		nom, _, _ := strings.Cut(v, "=")
		if slices.Contains([]string{"PATH", "HOME", "TMPDIR", "LANG", "TZ"}, nom) || strings.HasPrefix(nom, "DOTNET_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	// Groupe de processus à part, pour arrêter aussi les enfants d'EI.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	texte := &tampon{max: 4 << 20}
	cmd.Stdout = texte
	cmd.Stderr = texte
	errLancement := cmd.Run()
	if ctxEI.Err() != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("conversion arrêtée après %s", c.config.EITimeout)
	}

	// Le code de retour d'EI vaut 0 même en cas d'échec : seule la ligne
	// « Processed - {…} » fait foi.
	resultat, trouve := lireResultat(texte.Bytes())
	if !trouve {
		if errLancement != nil {
			return nil, fmt.Errorf("Elite Insights n'a pas rendu de résultat (%w)", errLancement)
		}
		return nil, errors.New("Elite Insights n'a pas rendu de résultat")
	}
	if !resultat.Parsed {
		err := fmt.Errorf("Elite Insights a refusé le log (%s)", resultat.Reason)
		// Setting couvre notamment les combats trop courts.
		if resultat.Reason == "FileContent" || resultat.Reason == "Setting" {
			return nil, erreurDefinitive{err}
		}
		return nil, err
	}
	fichiers, _ := filepath.Glob(filepath.Join(sortie, "*.json"))
	if len(fichiers) != 1 {
		return nil, fmt.Errorf("%d JSON produits au lieu d'un", len(fichiers))
	}
	return os.ReadFile(fichiers[0])
}

type resultatEI struct {
	Parsed bool   `json:"parsed"`
	Reason string `json:"reason"`
}

func lireResultat(sortie []byte) (r resultatEI, trouve bool) {
	s := bufio.NewScanner(bytes.NewReader(sortie))
	s.Buffer(nil, 4<<20)
	for s.Scan() {
		if _, objet, ok := strings.Cut(s.Text(), "Processed - "); ok {
			trouve = json.Unmarshal([]byte(objet), &r) == nil
		}
	}
	return
}

// tampon garde la fin de la sortie d'EI, là où se trouve le résultat.
type tampon struct {
	bytes.Buffer
	max int
}

func (t *tampon) Write(p []byte) (int, error) {
	if trop := t.Len() + len(p) - t.max; trop > 0 {
		t.Next(trop)
	}
	return t.Buffer.Write(p)
}

func copier(source, destination string) error {
	e, err := os.Open(source)
	if err != nil {
		return err
	}
	defer e.Close()
	s, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(s, e)
	return errors.Join(err, s.Close())
}

func ecrireGzip(chemin string, contenu []byte) error {
	f, err := os.OpenFile(chemin, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	z := gzip.NewWriter(f)
	_, err = z.Write(contenu)
	return errors.Join(err, z.Close(), f.Sync(), f.Close())
}
