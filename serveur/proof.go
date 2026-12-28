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

// Password proof, computed by the browser. Only its Argon2id hash
// is kept: a copy of the database allows neither signing in nor
// trying passwords cheaply.

const (
	argonMemory  = 19 * 1024 // KiB
	argonRounds  = 2
	argonThreads = 1
	// Each computation takes 19 MiB: beyond that, requests wait their turn.
	concurrentHashes = 4
)

var base64url = base64.RawURLEncoding.Strict()

// decodeProof expects exactly 256 bits.
func decodeProof(text string) ([]byte, bool) {
	p, err := base64url.DecodeString(text)
	return p, err == nil && len(p) == 32
}

type proofHasher struct {
	places chan struct{}
	fake   string
}

func newProofHasher() *proofHasher {
	p := &proofHasher{places: make(chan struct{}, concurrentHashes)}
	random := make([]byte, 32)
	rand.Read(random)
	p.fake, _ = p.hashProof(context.Background(), random)
	return p
}

func (p *proofHasher) compute(ctx context.Context, proof, salt []byte, memory, rounds uint32, threads uint8, size uint32) ([]byte, error) {
	select {
	case p.places <- struct{}{}:
		defer func() { <-p.places }()
		return argon2.IDKey(proof, salt, rounds, memory, threads, size), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// hashProof keeps its settings in the result, so that they can be changed.
func (p *proofHasher) hashProof(ctx context.Context, proof []byte) (string, error) {
	salt := make([]byte, 16)
	rand.Read(salt)
	h, err := p.compute(ctx, proof, salt, argonMemory, argonRounds, argonThreads, 32)
	return fmt.Sprintf("%d$%d$%d$%s$%s", argonMemory, argonRounds, argonThreads, base64url.EncodeToString(salt), base64url.EncodeToString(h)), err
}

// check compares in constant time. Without a known hash (unknown address),
// it does the same computation and refuses.
func (p *proofHasher) check(ctx context.Context, proof []byte, known string) (bool, error) {
	exists := known != ""
	if !exists {
		known = p.fake
	}
	var memory, rounds uint32
	var threads uint8
	var rest string
	_, err := fmt.Sscanf(known, "%d$%d$%d$%s", &memory, &rounds, &threads, &rest)
	salt64, h64, _ := strings.Cut(rest, "$")
	salt, errSalt := base64url.DecodeString(salt64)
	wanted, errH := base64url.DecodeString(h64)
	if err := errors.Join(err, errSalt, errH); err != nil || len(wanted) == 0 {
		return false, errors.New("unreadable password hash")
	}
	h, err := p.compute(ctx, proof, salt, memory, rounds, threads, uint32(len(wanted)))
	return err == nil && subtle.ConstantTimeCompare(h, wanted) == 1 && exists, err
}
