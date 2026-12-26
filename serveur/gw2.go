package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Vérification d'un joueur auprès de l'API officielle, avec une sous-clé
// temporaire fabriquée par son navigateur. Elle n'est ni gardée ni journalisée,
// et passe dans un en-tête : une erreur réseau, qui cite l'adresse, ne la
// montre donc pas.

// Au-delà de cette version du schéma, tokeninfo donne type, dates et urls.
const schemaGW2 = "2019-05-22T00:00:00.000Z"

// Une sous-clé est un JWT ; une clé principale n'a pas de point. Elle est
// ainsi refusée sans même être transmise.
var formatSousCle = regexp.MustCompile(`^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$`)

var (
	errSousCle = errors.New("sous-clé refusée")
	errGW2     = errors.New("API de Guild Wars 2 indisponible")
)

// Écart toléré entre notre horloge et celle d'ArenaNet.
const ecartHorloge = time.Minute

// urlsDefi : la sous-clé doit être limitée à ces adresses. La dernière n'existe
// pas chez ArenaNet : elle porte le défi, signé avec la sous-clé.
func urlsDefi(defi string) []string {
	return []string{"/v2/tokeninfo", "/v2/account", "/v2/account/historique-" + defi}
}

type clientGW2 struct {
	adresse string
	http    *http.Client
}

func nouveauClientGW2(adresse string) *clientGW2 {
	return &clientGW2{adresse, &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (g *clientGW2) lire(ctx context.Context, chemin, sousCle string, v any) error {
	r, err := http.NewRequestWithContext(ctx, "GET", g.adresse+chemin+"?v="+schemaGW2, nil)
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+sousCle)
	rep, err := g.http.Do(r)
	if err != nil {
		return fmt.Errorf("%w : %w", errGW2, err)
	}
	defer rep.Body.Close()
	switch rep.StatusCode {
	case http.StatusOK:
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden:
		return errSousCle
	default:
		return fmt.Errorf("%w : code %d", errGW2, rep.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(rep.Body, 1<<20)).Decode(v); err != nil {
		return fmt.Errorf("%w : réponse illisible", errGW2)
	}
	return nil
}

type compteGW2 struct {
	ID      string    `json:"id"`
	Nom     string    `json:"name"`
	Guildes *[]string `json:"guilds"`
}

// verifier contrôle que la sous-clé est limitée à ces adresses (urlsDefi pour
// répondre à un défi) et à ces dates, puis lit le compte.
func (g *clientGW2) verifier(ctx context.Context, sousCle string, urls []string, creeLe, expireLe time.Time) (c compteGW2, err error) {
	var t struct {
		Type        string    `json:"type"`
		Permissions []string  `json:"permissions"`
		URLs        []string  `json:"urls"`
		EmiseLe     time.Time `json:"issued_at"`
		ExpireLe    time.Time `json:"expires_at"`
	}
	if err = g.lire(ctx, "/v2/tokeninfo", sousCle, &t); err != nil {
		return
	}
	voulues := slices.Clone(urls)
	slices.Sort(voulues)
	slices.Sort(t.URLs)
	switch {
	case t.Type != "Subtoken",
		!slices.Equal(t.Permissions, []string{"account"}),
		!slices.Equal(t.URLs, voulues),
		t.EmiseLe.Before(creeLe.Add(-ecartHorloge)),
		t.ExpireLe.IsZero(), t.ExpireLe.After(expireLe.Add(time.Second)):
		return c, errSousCle
	}
	if err = g.lire(ctx, "/v2/account", sousCle, &c); err != nil {
		return
	}
	// Une réponse incomplète n'est pas une preuve de départ de la guilde.
	if c.ID == "" || c.Nom == "" || c.Guildes == nil {
		return c, fmt.Errorf("%w : compte incomplet", errGW2)
	}
	c.ID = strings.ToUpper(c.ID)
	return
}
