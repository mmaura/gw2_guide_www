package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Preuve du mot de passe, calculée par le navigateur. Seule son empreinte
// Argon2id est gardée : une copie de la base ne permet ni de se connecter, ni
// d'essayer des mots de passe à bas prix.

const (
	argonMemoire = 19 * 1024 // Kio
	argonTours   = 2
	argonFils    = 1
	// Chaque calcul prend 19 Mio : au-delà, les demandes attendent leur tour.
	calculsSimultanes = 4
)

var base64url = base64.RawURLEncoding.Strict()

// lirePreuve attend exactement 256 bits.
func lirePreuve(texte string) ([]byte, bool) {
	p, err := base64url.DecodeString(texte)
	return p, err == nil && len(p) == 32
}

type proofHasher struct {
	places  chan struct{}
	factice string
}

func newProofHasher() *proofHasher {
	p := &proofHasher{places: make(chan struct{}, calculsSimultanes)}
	alea := make([]byte, 32)
	rand.Read(alea)
	p.factice, _ = p.empreindre(context.Background(), alea)
	return p
}

func (p *proofHasher) calculer(ctx context.Context, preuve, sel []byte, memoire, tours uint32, fils uint8, taille uint32) ([]byte, error) {
	select {
	case p.places <- struct{}{}:
		defer func() { <-p.places }()
		return argon2.IDKey(preuve, sel, tours, memoire, fils, taille), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// empreindre garde ses réglages dans le résultat, pour pouvoir les changer.
func (p *proofHasher) empreindre(ctx context.Context, preuve []byte) (string, error) {
	sel := make([]byte, 16)
	rand.Read(sel)
	h, err := p.calculer(ctx, preuve, sel, argonMemoire, argonTours, argonFils, 32)
	return fmt.Sprintf("%d$%d$%d$%s$%s", argonMemoire, argonTours, argonFils, base64url.EncodeToString(sel), base64url.EncodeToString(h)), err
}

// verifier compare à temps constant. Sans empreinte connue (adresse inconnue),
// elle fait le même calcul et refuse.
func (p *proofHasher) verifier(ctx context.Context, preuve []byte, connue string) (bool, error) {
	existe := connue != ""
	if !existe {
		connue = p.factice
	}
	var memoire, tours uint32
	var fils uint8
	var reste string
	_, err := fmt.Sscanf(connue, "%d$%d$%d$%s", &memoire, &tours, &fils, &reste)
	sel64, h64, _ := strings.Cut(reste, "$")
	sel, errSel := base64url.DecodeString(sel64)
	voulu, errH := base64url.DecodeString(h64)
	if err := errors.Join(err, errSel, errH); err != nil || len(voulu) == 0 {
		return false, errors.New("empreinte de mot de passe illisible")
	}
	h, err := p.calculer(ctx, preuve, sel, memoire, tours, fils, uint32(len(voulu)))
	return err == nil && subtle.ConstantTimeCompare(h, voulu) == 1 && existe, err
}
