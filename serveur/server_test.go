package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// fakeEI mimics the command line of Elite Insights: a fake log holds,
// after "EVTC", the JSON to return or a word that picks the failure.
const fakeEI = `
[ -z "$SMTP_PASSWORD" ] || exit 1 # our settings must not reach it
output=$(sed -n 's/^OutLocation=//p' "$2")
grep -q '^UploadToDPSReports=false' "$2" && grep -q '^UploadToWingman=false' "$2" || exit 1
body=$(tail -c +5 "$3")
case "$body" in
REFUS*) echo 'Processed - {"parsed":false,"reason":"FileContent"}' ;;
PANNE*) echo 'Processed - {"parsed":false,"reason":"Fatal"}' ;;
MUET*) echo rien ;;
LENT*) sleep 60 & wait ;;
*) printf %s "$body" > "$output/log.json"; echo 'Processed - {"parsed":true}' ;;
esac
`

// parallelPool is the pool of the tests that send simultaneous requests.
const parallelPool = 4

// withPool sets the size of the connection pool, whatever the machine.
func withPool(address string, size int) string {
	u, _ := url.Parse(address)
	q := u.Query()
	q.Set("pool_max_conns", fmt.Sprint(size))
	u.RawQuery = q.Encode()
	return u.String()
}

// emptyDatabase creates a throwaway database on the test PostgreSQL (local.sh tester).
func emptyDatabase(t *testing.T) string {
	t.Helper()
	address := os.Getenv("TEST_DATABASE_URL")
	if address == "" {
		t.Fatal("TEST_DATABASE_URL is missing: run \"sh serveur/local.sh tester\"")
	}
	ctx := context.Background()
	c, err := pgx.Connect(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	name := "test_" + strings.ToLower(rand.Text())
	if _, err := c.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
		c.Close(ctx)
	})
	u, _ := url.Parse(address)
	u.Path = name
	return u.String()
}

type bench struct {
	*testing.T
	config  Config
	db      *Database
	queue   *Converter
	api     http.Handler
	account int64  // verified, member of "guildA" only
	token   string // its site session
}

// internalAPI gives access to the settings of the API under test.
func (b *bench) internalAPI() *API { return b.api.(*API) }

// mount prepares a server whose pool has a single connection: code that asks for
// a second one while holding the first blocks at once, on any machine, instead of
// only under load on a small one. Tests of simultaneous requests use parallelPool.
func mount(t *testing.T, configure func(*Config)) *bench {
	t.Helper()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	dir := t.TempDir()
	script := filepath.Join(dir, "ei.sh")
	os.WriteFile(script, []byte(fakeEI), 0o600)
	c := Config{
		DataDir: filepath.Join(dir, "data"), EICommand: []string{"sh", script},
		Origins: []string{"https://permis.example"}, EITimeout: 10 * time.Second, MaxAttempts: 2,
		MaxSize: 1 << 20, MaxRawSize: 1 << 20, UploadsPerMin: 100, Tolerance: 10 * time.Second,
		Lease: time.Minute, DatabaseURL: withPool(emptyDatabase(t), 1), SiteDuration: time.Hour, DeviceDuration: 48 * time.Hour, RequestsPerIP: 1000,
		UploadQuotaCount: 1000, UploadQuotaSize: 1 << 30, UploadQuotaPeriod: 24 * time.Hour, MaxDevices: 100,
		QueueMaxPerAccount: 1000, QueueMaxTotal: 1000, MinFreeSpace: 1,
		AccountHashSecret: []byte(strings.Repeat("test-secret-", 3)),
	}
	if configure != nil {
		configure(&c)
	}
	b, err := openDatabase(context.Background(), c.DatabaseURL, c.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	var account int64
	if err := b.QueryRow(context.Background(), `WITH c AS (
			INSERT INTO accounts (gw2_id, name, membership_verified_at, email, password_hash)
			VALUES ('BENCH', 'Bench.0000', now(), 'bench@exemple.test', 'x') RETURNING id)
		INSERT INTO account_guilds (account_id, guild_id) SELECT id, $1 FROM c RETURNING account_id`, guildA).Scan(&account); err != nil {
		t.Fatal(err)
	}
	_, token, err := createToken(context.Background(), b, "password", &account, "Bench", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	f := newConverter(b, c)
	return &bench{t, c, b, f, newAPI(b, c, f), account, token}
}

func (b *bench) call(method, path, token string, body []byte) (int, map[string]any) {
	b.Helper()
	// A request waiting for a connection that never comes must fail quickly.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r := httptest.NewRequest(method, path, bytes.NewReader(body)).WithContext(ctx)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	b.api.ServeHTTP(w, r)
	if ctx.Err() != nil {
		b.Fatalf("%s %s: no answer in time, second connection requested inside a transaction?", method, path)
	}
	var v map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		b.Fatalf("%s %s: non-JSON response %q", method, path, w.Body)
	}
	b.checkError(method+" "+path, w.Code, v)
	return w.Code, v
}

func (b *bench) expect(what string, got, want any) {
	b.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		b.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func (b *bench) send(content string) string {
	b.Helper()
	code, v := b.call("POST", "/api/logs", b.token, []byte("EVTC"+content))
	b.expect("upload code", code, 202)
	return fmt.Sprint(v["id"])
}

// drain converts every waiting log, in order of arrival whatever the account:
// the number of a fight then tells its log. TestQueueTurns covers the turns.
func (b *bench) drain() {
	b.Helper()
	for {
		b.exec("DELETE FROM conversion_turns")
		t, err := b.queue.take(context.Background())
		if err != nil {
			return
		}
		b.queue.process(context.Background(), t)
	}
}

func (b *bench) logState(id string) map[string]any {
	b.Helper()
	_, v := b.call("GET", "/api/logs/"+id, b.token, nil)
	return v
}

// fightEI builds an Elite Insights JSON with two main targets.
// An account written "name@guild" represents that guild.
func fightEI(boss int, success bool, startedAt string, duration int, accounts ...string) string {
	players := []map[string]any{{"account": "PNJ", "friendlyNPC": true}}
	for _, c := range accounts {
		c, g, represented := strings.Cut(c, "@")
		j := map[string]any{"account": c, "name": "P " + c, "profession": "Herald", "group": 1}
		if represented {
			j["guildID"] = g
		}
		players = append(players, j)
	}
	j, _ := json.Marshal(map[string]any{
		"eliteInsightsVersion": "0", "triggerID": boss, "fightName": "Boss", "success": success,
		"isCM": true, "fractalScale": 97, "durationMS": duration, "timeStartStd": startedAt, "instanceIP": "192.0.2.1",
		"targets": []map[string]any{
			{"id": 1, "name": "A", "healthPercentBurned": 100}, {"id": 2, "name": "B", "healthPercentBurned": 40.5},
			{"id": 3, "name": "Sbire", "healthPercentBurned": 0}},
		"players": players,
		"phases":  []map[string]any{{"targetPriorities": map[string]string{"0": "MAIN", "1": "MAIN", "2": "BLOCKING"}}},
	})
	return string(j)
}

func TestFullJourney(t *testing.T) {
	t.Setenv("SMTP_PASSWORD", "secret")
	b := mount(t, nil)
	content := fightEI(7, false, "2026-01-02 21:00:00 +01:00", 5000, "a.1", "b.2")
	id := b.send(content)
	b.expect("status before", b.logState(id)["status"], statusPending)
	b.drain()
	b.expect("status after", b.logState(id)["status"], statusDone)

	code, c := b.call("GET", "/api/fights/1", b.token, nil)
	b.expect("code", code, 200)
	b.expect("result", c["result"], "try")
	b.expect("UTC date", c["started_at"], "2026-01-02T20:00:00Z")
	b.expect("health left, average of the 2 main targets", c["health_left"], 29.75)
	b.expect("targets", len(c["targets"].([]any)), 2)
	b.expect("players without NPCs", len(c["players"].([]any)), 2)
	b.expect("cm", c["cm"], true)

	code, v := b.call("POST", "/api/logs", b.token, []byte("EVTC"+content))
	b.expect("exact duplicate", fmt.Sprint(code, v["id"], v["duplicate"]), "200 1 true")

	// The address of the instance is not in the kept JSON.
	filepath.Walk(b.db.folder, func(p string, i os.FileInfo, _ error) error {
		if i.IsDir() || strings.HasSuffix(p, ".evtc") {
			return nil
		}
		data, _ := os.ReadFile(p)
		if strings.HasSuffix(p, ".gz") {
			z, err := gzip.NewReader(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			data, _ = io.ReadAll(z)
			if !bytes.Contains(data, []byte("triggerID")) {
				t.Error("kept JSON incomplete")
			}
		}
		if bytes.Contains(data, []byte("192.0.2.1")) || bytes.Contains(data, []byte(b.token)) {
			t.Errorf("sensitive data in %s", filepath.Base(p))
		}
		return nil
	})
	leftovers, _ := os.ReadDir(filepath.Join(b.db.folder, "tmp"))
	b.expect("temporary files", len(leftovers), 0)
}

func TestSameFight(t *testing.T) {
	b := mount(t, nil)
	b.send(fightEI(7, false, "2026-01-02 20:00:00 +00:00", 4000, "a.1", "b.2")) // left before the end
	b.send(fightEI(7, true, "2026-01-02 20:00:03 +00:00", 9000, "b.2", "a.1"))  // same fight
	b.send(fightEI(7, false, "2026-01-02 20:00:04 +00:00", 9500, "a.1", "b.2")) // does not degrade the down
	b.send(fightEI(7, true, "2026-01-02 20:01:00 +00:00", 9000, "a.1", "b.2"))  // too late
	b.send(fightEI(7, true, "2026-01-02 20:00:03 +00:00", 9000, "a.1", "c.3"))  // other group
	b.send(fightEI(8, true, "2026-01-02 20:00:03 +00:00", 9000, "a.1", "b.2"))  // other boss
	b.drain()
	_, v := b.call("GET", "/api/fights", b.token, nil)
	b.expect("fights", v["total"], 4)
	_, c := b.call("GET", "/api/fights/1", b.token, nil)
	b.expect("merged fight", fmt.Sprint(c["result"], c["duration_ms"], c["health_left"], c["logs"], len(c["players"].([]any))), "down9000 0 [1 2 3] 2")
}

func TestFilters(t *testing.T) {
	b := mount(t, nil)
	for i, boss := range []int{7, 7, 8} {
		b.send(fightEI(boss, i == 0, fmt.Sprintf("2026-01-0%d 20:00:00 +00:00", i+1), 1000, "a.1"))
	}
	b.drain()
	for _, tc := range []struct {
		q           string
		code, total int
		first       string
	}{
		{"", 200, 3, "3"}, {"?boss=7", 200, 2, "2"}, {"?boss=7&boss=8", 200, 3, "3"},
		{"?result=down", 200, 1, "1"}, {"?from=2026-01-02", 200, 2, "3"},
		{"?from=2026-01-02&to=2026-01-03", 200, 1, "2"}, {"?boss=7&result=try&to=2026-01-02T20:00:01Z", 200, 1, "2"},
		{"?per_page=1&page=2", 200, 3, "2"}, {"?page=9", 200, 3, ""},
		{"?boss=x", 400, 0, ""}, {"?result=x", 400, 0, ""}, {"?from=hier", 400, 0, ""}, {"?per_page=1000", 400, 0, ""},
	} {
		code, v := b.call("GET", "/api/fights"+tc.q, b.token, nil)
		b.expect(tc.q+" code", code, tc.code)
		if code != 200 {
			continue
		}
		b.expect(tc.q+" total", v["total"], tc.total)
		first := ""
		if l := v["fights"].([]any); len(l) > 0 {
			first = fmt.Sprint(l[0].(map[string]any)["id"])
		}
		b.expect(tc.q+" first", first, tc.first)
	}
}

func TestTokens(t *testing.T) {
	b := mount(t, nil)
	for _, route := range []string{"POST /api/logs", "GET /api/logs/1", "GET /api/account"} {
		m, c, _ := strings.Cut(route, " ")
		for _, j := range []string{"", "faux"} {
			code, _ := b.call(m, c, j, nil)
			b.expect(route+" without a valid token", code, 401)
		}
	}
	code, _ := b.call("GET", "/api/account?token="+b.token, "", nil)
	b.expect("token in the address", code, 401)
	code, _ = b.call("GET", "/api/health", "", nil)
	b.expect("health", code, 200)
	code, _ = b.call("GET", "/api/account", b.token, nil)
	b.expect("valid token", code, 200)
	if err := b.db.revokeToken(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	code, _ = b.call("GET", "/api/account", b.token, nil)
	b.expect("revoked token", code, 401)
}

func archive(t *testing.T, contents ...string) []byte {
	t.Helper()
	var s bytes.Buffer
	z := zip.NewWriter(&s)
	for i, c := range contents {
		w, _ := z.Create(fmt.Sprintf("../../%d", i)) // hostile name, never used
		io.WriteString(w, c)
	}
	z.Close()
	return s.Bytes()
}

func TestRefusedUploads(t *testing.T) {
	b := mount(t, nil)
	good := archive(t, "EVTC"+strings.Repeat("x", 5000))
	bomb := archive(t, "EVTC"+strings.Repeat("\x00", 2<<20))
	if len(bomb) > 1<<20 {
		t.Fatal("the bomb must pass the upload limit")
	}
	for _, tc := range []struct {
		name string
		body []byte
		code int
	}{
		{"empty", nil, 422}, {"text", []byte("bonjour"), 422}, {"zip bomb", bomb, 422},
		{"truncated archive", good[:len(good)/2], 422}, {"two files", archive(t, "EVTC1", "EVTC2"), 422},
		{"other content", archive(t, "MZ....."), 422}, {"too large", make([]byte, 1<<20+1), 413}, {"good archive", good, 202},
	} {
		code, _ := b.call("POST", "/api/logs", b.token, tc.body)
		b.expect(tc.name, code, tc.code)
	}
	// Without Content-Length, the limit applies while reading.
	r := httptest.NewRequest("POST", "/api/logs", io.MultiReader(bytes.NewReader(make([]byte, 1<<20+1))))
	r.ContentLength = -1
	r.Header.Set("Authorization", "Bearer "+b.token)
	w := httptest.NewRecorder()
	b.api.ServeHTTP(w, r)
	b.expect("too large, hidden size", w.Code, 413)
	var n int
	b.db.QueryRow(context.Background(), "SELECT count(*) FROM logs").Scan(&n)
	b.expect("logs recorded", n, 1)
}

func TestRateLimit(t *testing.T) {
	b := mount(t, func(c *Config) { c.UploadsPerMin = 2 })
	b.send("1")
	b.send("2")
	code, _ := b.call("POST", "/api/logs", b.token, []byte("EVTC3"))
	b.expect("3rd upload", code, 429)
	_, otherToken, _ := createToken(context.Background(), b.db, "device", &b.account, "Autre", time.Hour)
	code, _ = b.call("POST", "/api/logs", otherToken, []byte("EVTC3"))
	b.expect("other device of the same account", code, 429)
	var other int64
	b.db.QueryRow(context.Background(), `INSERT INTO accounts (gw2_id, name, membership_verified_at, email, password_hash)
		VALUES ('OTHER', 'Other.0000', now(), 'other@exemple.test', 'x') RETURNING id`).Scan(&other)
	_, otherToken, _ = createToken(context.Background(), b.db, "device", &other, "Autre", time.Hour)
	code, _ = b.call("POST", "/api/logs", otherToken, []byte("EVTC3"))
	b.expect("other account", code, 202)
	l := rateLimiter{number: 60}
	t0 := time.Now()
	for range 60 {
		l.take("1", t0)
	}
	b.expect("empty bucket", l.take("1", t0) > 0, true)
	b.expect("bucket after 2 s", l.take("1", t0.Add(2*time.Second)), time.Duration(0))
}

func TestFailuresAndAttempts(t *testing.T) {
	b := mount(t, func(c *Config) { c.EITimeout = 300 * time.Millisecond })
	refused, failure, silent, slow, fake := b.send("REFUS"), b.send("PANNE"), b.send("MUET"), b.send("LENT"), b.send("{}")
	began := time.Now()
	b.drain()
	if d := time.Since(began); d > 8*time.Second {
		t.Errorf("the maximum delay is not respected: %s", d)
	}
	for id, attempts := range map[string]int{refused: 1, failure: 2, silent: 2, slow: 2, fake: 1} {
		e := b.logState(id)
		b.expect("log "+id, fmt.Sprint(e["status"], e["attempts"]), fmt.Sprint(statusFailed, attempts))
	}
}

func (b *bench) exec(query string, args ...any) {
	b.Helper()
	if _, err := b.db.Exec(context.Background(), query, args...); err != nil {
		b.Fatal(err)
	}
}

func TestResume(t *testing.T) {
	b := mount(t, nil)
	ctx := context.Background()
	id := b.send(fightEI(7, true, "2026-01-02 20:00:00 +00:00", 1, "a.1"))
	lost, err := b.queue.take(ctx)
	if err != nil {
		t.Fatal(err)
	}
	b.expect("taken", b.logState(id)["status"], statusProcessing)
	b.drain()
	b.expect("live lease: log left alone", b.logState(id)["status"], statusProcessing)
	b.exec("UPDATE logs SET lease_expires_at = now() - interval '1 second'")
	retaken, err := b.queue.take(ctx)
	if err != nil {
		t.Fatal(err)
	}
	b.queue.process(ctx, lost) // the former instance wakes up: it touches nothing
	b.expect("lost lease", fmt.Sprint(b.logState(id)["status"], b.logState(id)["attempts"], b.logState(id)["fight_id"]), "processing2 <nil>")
	b.queue.process(ctx, retaken)
	b.expect("retaken", fmt.Sprint(b.logState(id)["status"], b.logState(id)["attempts"]), "done2")

	// A log interrupted at every attempt is not retried forever.
	id = b.send("PANNE")
	b.exec("UPDATE logs SET status = $1, attempts = 2, lease = 'x', lease_expires_at = now() - interval '1 second' WHERE status = $2", statusProcessing, statusPending)
	b.drain()
	b.expect("set aside", b.logState(id)["status"], statusFailed)

	// A clean stop during a conversion costs no attempt.
	id = b.send("LENT")
	ctx, cancel := context.WithCancel(ctx)
	time.AfterFunc(500*time.Millisecond, cancel)
	b.queue.Run(ctx)
	b.expect("clean stop", fmt.Sprint(b.logState(id)["status"], b.logState(id)["attempts"]), "pending0")
}

// A conversion longer than the lease keeps it; a stolen lease stops it.
func TestLeaseRenewed(t *testing.T) {
	b := mount(t, func(c *Config) {
		c.Lease = 600 * time.Millisecond
		c.EITimeout = 1500 * time.Millisecond
		c.MaxAttempts = 1
	})
	id := b.send("LENT")
	p, _ := b.queue.take(context.Background())
	done := make(chan struct{})
	go func() { b.queue.process(context.Background(), p); close(done) }()
	time.Sleep(time.Second)
	if _, err := b.queue.take(context.Background()); err == nil {
		t.Error("log taken during its conversion")
	}
	<-done
	b.expect("timed out", b.logState(id)["status"], statusFailed)

	b.exec("UPDATE logs SET status = $1, attempts = 0", statusPending)
	p, _ = b.queue.take(context.Background())
	time.AfterFunc(300*time.Millisecond, func() { b.exec("UPDATE logs SET lease = 'autre', lease_expires_at = now() + interval '1 hour'") })
	began := time.Now()
	b.queue.process(context.Background(), p)
	if d := time.Since(began); d > 1200*time.Millisecond {
		t.Errorf("conversion not interrupted after the lease was lost: %s", d)
	}
	b.expect("stolen lease", b.logState(id)["status"], statusProcessing)
}

// Two instances of the server, same database and same folder.
func TestTwoInstances(t *testing.T) {
	b := mount(t, func(c *Config) { c.DatabaseURL = withPool(c.DatabaseURL, parallelPool) })
	second, err := openDatabase(context.Background(), b.config.DatabaseURL, b.config.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	f2 := newConverter(second, b.config)
	api2 := newAPI(second, b.config, f2)

	// 10 fights, each seen by 4 players, each log sent twice at once.
	var g sync.WaitGroup
	var accepted, duplicates atomic.Int32
	for fight := range 10 {
		for player := range 4 {
			body := "EVTC" + fightEI(7, player == 3, fmt.Sprintf("2026-01-02 20:%02d:0%d +00:00", fight, player), 1000+player, "a.1", "b.2")
			for _, api := range []http.Handler{b.api, api2} {
				g.Go(func() {
					r := httptest.NewRequest("POST", "/api/logs", strings.NewReader(body))
					r.Header.Set("Authorization", "Bearer "+b.token)
					w := httptest.NewRecorder()
					api.ServeHTTP(w, r)
					switch w.Code {
					case 202:
						accepted.Add(1)
					case 200:
						duplicates.Add(1)
					default:
						t.Errorf("upload: %d %s", w.Code, w.Body)
					}
				})
			}
		}
	}
	g.Wait()
	b.expect("accepted uploads and duplicates", fmt.Sprint(accepted.Load(), duplicates.Load()), "40 40")

	var taken sync.Map
	for _, f := range []*Converter{b.queue, b.queue, f2, f2} {
		g.Go(func() {
			for {
				p, err := f.take(context.Background())
				if err != nil {
					return
				}
				if _, already := taken.LoadOrStore(p.id, true); already {
					t.Errorf("log %d taken twice", p.id)
				}
				f.process(context.Background(), p)
			}
		})
	}
	g.Wait()
	_, v := b.call("GET", "/api/fights?result=down", b.token, nil)
	b.expect("merged fights", v["total"], 10)
	_, v = b.call("GET", "/api/fights", b.token, nil)
	b.expect("no duplicate fight", v["total"], 10)
	for _, c := range v["fights"].([]any) {
		b.expect("logs per fight", c.(map[string]any)["log_count"], 4)
	}
}

func TestCORS(t *testing.T) {
	b := mount(t, nil)
	for origin, want := range map[string]string{"https://permis.example": "https://permis.example", "https://autre.example": ""} {
		for _, m := range []string{"OPTIONS", "GET"} {
			r := httptest.NewRequest(m, "/api/fights", nil)
			r.Header.Set("Origin", origin)
			r.Header.Set("Access-Control-Request-Method", "GET")
			w := httptest.NewRecorder()
			b.api.ServeHTTP(w, r)
			b.expect(m+" "+origin, w.Header().Get("Access-Control-Allow-Origin"), want)
		}
	}
}

func TestMigrationRepeatable(t *testing.T) {
	b := mount(t, nil)
	reopened, err := openDatabase(context.Background(), b.config.DatabaseURL, b.config.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if _, ok, _ := reopened.checkToken(context.Background(), b.token); !ok {
		t.Error("data lost on reopening")
	}
}
