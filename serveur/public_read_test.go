package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// publicLog is a conversion whose raw JSON holds account names in every place
// known in Elite Insights, and character names that never contain them.
func publicLog(t *testing.T) string {
	t.Helper()
	var log map[string]any
	d := json.NewDecoder(strings.NewReader(detailsFictifs))
	d.UseNumber() // some instants are too large for a float64
	if err := d.Decode(&log); err != nil {
		t.Fatal(err)
	}
	log["fightName"], log["success"], log["timeStartStd"] = "Boss", true, "2026-01-02 20:00:00 +00:00"
	log["recordedBy"], log["recordedAccountBy"] = "A", "Secret.0001"
	for i, p := range log["players"].([]any) {
		p.(map[string]any)["account"] = fmt.Sprintf("Secret.%04d", i)
	}
	s, _ := json.Marshal(log)
	return string(s)
}

// read returns a raw answer, decompressed if needed.
func (b *banc) read(path, token, encoding string) (code int, body, vary string) {
	b.Helper()
	r := httptest.NewRequest("GET", path, nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	r.Header.Set("Accept-Encoding", encoding)
	w := httptest.NewRecorder()
	b.api.ServeHTTP(w, r)
	var source io.Reader = w.Body
	if w.Header().Get("Content-Encoding") == "gzip" {
		z, err := gzip.NewReader(w.Body)
		if err != nil {
			b.Fatal(err)
		}
		source = z
	}
	s, err := io.ReadAll(source)
	if err != nil {
		b.Fatal(err)
	}
	return w.Code, string(s), strings.Join(w.Header().Values("Vary"), ", ")
}

func TestPublicReading(t *testing.T) {
	b := monter(t, nil)
	token := func(kind string) string {
		b.Helper()
		_, clear, err := createToken(context.Background(), b.base, kind, &b.account, kind, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return clear
	}
	device, expired, revoked := token("device"), token("password"), token("password")
	b.envoyer(publicLog(t))
	b.vider()
	b.sql("UPDATE uploads SET guild_id = NULL, guild_ids = '{}'") // a fight without guild is public too
	b.sql("UPDATE tokens SET expires_at = now() - interval '1 second' WHERE secret_hash = $1", hashSecret(expired))
	b.sql("UPDATE tokens SET revoked_at = now() WHERE secret_hash = $1", hashSecret(revoked))

	for _, reader := range []struct {
		name, token string
		names       bool
	}{
		{"visitor", "", false}, {"unknown token", "unknown", false}, {"expired session", expired, false},
		{"revoked session", revoked, false}, {"device", device, false}, {"session", b.jeton, true},
	} {
		for _, path := range []string{"/api/fights", "/api/fights/1", "/api/fights/1/details"} {
			for _, encoding := range []string{"", "gzip"} {
				what := fmt.Sprintf("%s, %s %s", reader.name, path, encoding)
				code, body, vary := b.read(path, reader.token, encoding)
				b.attendu(what, code, 200)
				b.attendu(what+": cache key", strings.Contains(vary, "Authorization"), true)
				list := path == "/api/fights"
				if !list {
					b.attendu(what+": characters", strings.Count(body, `"character_name"`), 3)
				}
				if reader.names && !list {
					for _, account := range []string{"Secret.0001", "Secret.0002", "Secret.0003"} {
						b.attendu(what+": "+account, strings.Count(body, account), 1)
					}
				} else if strings.Contains(body, "Secret") || strings.Contains(body, "account_name") || strings.Contains(body, "Bench.0000") {
					t.Errorf("%s: account name in the answer", what)
				}
			}
		}
	}
	code, v := b.appel("GET", "/api/fights/2", "", nil)
	b.attendu("unknown fight", fmt.Sprint(code, " ", v["code"]), "404 fight_not_found")
	for _, bad := range []string{"", "unknown", expired, revoked} {
		code, _ = b.appel("GET", "/api/logs/1", bad, nil)
		b.attendu("logs stay private", code, 401)
	}
}
