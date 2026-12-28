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

// Verification of a player with the official API, with a temporary subtoken
// made by their browser. It is neither kept nor logged, and goes in a header:
// a network error, which quotes the address, therefore does not show
// it.

// Beyond this schema version, tokeninfo gives type, dates and urls.
const gw2Schema = "2019-05-22T00:00:00.000Z"

// A subtoken is a JWT; a main key has no dot. It is
// thus refused without even being forwarded.
var subtokenFormat = regexp.MustCompile(`^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$`)

var (
	errSubtoken = errors.New("sous-clé refusée")
	errGW2      = errors.New("API de Guild Wars 2 indisponible")
)

// Tolerated gap between our clock and ArenaNet's.
const clockGap = time.Minute

// challengeURLs: the subtoken must be limited to these addresses. The last one does not
// exist at ArenaNet: it carries the challenge, signed with the subtoken.
func challengeURLs(challenge string) []string {
	return []string{"/v2/tokeninfo", "/v2/account", "/v2/account/historique-" + challenge}
}

type gw2Client struct {
	address string
	http    *http.Client
}

func newGW2Client(address string) *gw2Client {
	return &gw2Client{address, &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (g *gw2Client) read(ctx context.Context, path, subtoken string, v any) error {
	r, err := http.NewRequestWithContext(ctx, "GET", g.address+path+"?v="+gw2Schema, nil)
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+subtoken)
	recorder, err := g.http.Do(r)
	if err != nil {
		return fmt.Errorf("%w : %w", errGW2, err)
	}
	defer recorder.Body.Close()
	switch recorder.StatusCode {
	case http.StatusOK:
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden:
		return errSubtoken
	default:
		return fmt.Errorf("%w : code %d", errGW2, recorder.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(recorder.Body, 1<<20)).Decode(v); err != nil {
		return fmt.Errorf("%w : réponse illisible", errGW2)
	}
	return nil
}

type gw2Account struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Guilds *[]string `json:"guilds"`
}

// verify checks that the subtoken is limited to these addresses (challengeURLs to
// answer a challenge) and to these dates, then reads the account.
func (g *gw2Client) verify(ctx context.Context, subtoken string, urls []string, createdAt, expiresAt time.Time) (c gw2Account, err error) {
	var t struct {
		Type        string    `json:"type"`
		Permissions []string  `json:"permissions"`
		URLs        []string  `json:"urls"`
		IssuedAt    time.Time `json:"issued_at"`
		ExpiresAt   time.Time `json:"expires_at"`
	}
	if err = g.read(ctx, "/v2/tokeninfo", subtoken, &t); err != nil {
		return
	}
	wanted := slices.Clone(urls)
	slices.Sort(wanted)
	slices.Sort(t.URLs)
	switch {
	case t.Type != "Subtoken",
		!slices.Equal(t.Permissions, []string{"account"}),
		!slices.Equal(t.URLs, wanted),
		t.IssuedAt.Before(createdAt.Add(-clockGap)),
		t.ExpiresAt.IsZero(), t.ExpiresAt.After(expiresAt.Add(time.Second)):
		return c, errSubtoken
	}
	if err = g.read(ctx, "/v2/account", subtoken, &c); err != nil {
		return
	}
	// An incomplete answer is not a proof of having left the guild.
	if c.ID == "" || c.Name == "" || c.Guilds == nil {
		return c, fmt.Errorf("%w : compte incomplet", errGW2)
	}
	c.ID = strings.ToUpper(c.ID)
	return
}
