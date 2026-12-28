package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// sender creates a verified account and one token per device name.
func (b *banc) sender(name string, devices ...string) (tokens []string) {
	b.Helper()
	var id int64
	if err := b.base.QueryRow(context.Background(), `INSERT INTO accounts (gw2_id, name, membership_verified_at, email, password_hash)
		VALUES ($1, $1, now(), $1 || '@exemple.test', 'x') RETURNING id`, name).Scan(&id); err != nil {
		b.Fatal(err)
	}
	for _, d := range devices {
		_, clear, err := createToken(context.Background(), b.base, "device", &id, d, time.Hour)
		if err != nil {
			b.Fatal(err)
		}
		tokens = append(tokens, clear)
	}
	return
}

// upload returns « status code » and Retry-After, 0 if absent.
func (b *banc) upload(token, content string) (string, int) {
	b.Helper()
	r := httptest.NewRequest("POST", "/api/logs", strings.NewReader("EVTC"+content))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	b.api.ServeHTTP(w, r)
	result := strconv.Itoa(w.Code)
	if w.Code >= 400 {
		_, after, _ := strings.Cut(w.Body.String(), `"code":"`)
		code, _, _ := strings.Cut(after, `"`)
		result += " " + code
		if errorCodes[code] == "" {
			b.Errorf("error outside the contract: %s", w.Body)
		}
	}
	wait, _ := strconv.Atoi(w.Header().Get("Retry-After"))
	return result, wait
}

func (b *banc) expectUpload(what, token, content, want string) int {
	b.Helper()
	got, wait := b.upload(token, content)
	b.attendu(what, got, want)
	return wait
}

func (b *banc) near(what string, got, want int) {
	b.Helper()
	if got > want || got < want-20 {
		b.Errorf("%s: %d s, expected about %d", what, got, want)
	}
}

func (b *banc) storedFiles() (n int) {
	filepath.Walk(b.base.folder, func(_ string, i os.FileInfo, _ error) error {
		if !i.IsDir() {
			n++
		}
		return nil
	})
	return
}

func TestUploadCountQuota(t *testing.T) {
	b := monter(t, func(c *Config) { c.UploadQuotaCount = 3 })
	pc := b.sender("One", "PC 1", "PC 2")
	other := b.sender("Two", "PC")[0]
	b.expectUpload("1st", pc[0], "1", "202")
	b.expectUpload("2nd, other device", pc[1], "2", "202")
	b.expectUpload("known log, not counted", pc[1], "1", "200")
	b.sql("UPDATE logs SET received_at = now() - interval '23 hours' WHERE id = 1")
	b.expectUpload("3rd, the last allowed", pc[0], "3", "202")
	files := b.storedFiles()
	b.near("until the oldest leaves", b.expectUpload("4th", pc[1], "4", "429 upload_quota_exceeded"), 3600)
	b.attendu("nothing kept from a refused log", b.storedFiles(), files)
	b.expectUpload("known log with a full quota", pc[0], "2", "200")
	b.expectUpload("known log of another player", other, "2", "200")
	b.expectUpload("other account", other, "5", "202")

	// Deleting the account, then creating it again, resets nothing.
	if err := b.base.detachByName(context.Background(), "One"); err != nil {
		t.Fatal(err)
	}
	b.sql("UPDATE accounts SET email = 'again@exemple.test', password_hash = 'x' WHERE name = 'One'")
	var id int64
	b.base.QueryRow(context.Background(), "SELECT id FROM accounts WHERE name = 'One'").Scan(&id)
	_, again, _ := createToken(context.Background(), b.base, "device", &id, "New PC", time.Hour)
	b.expectUpload("account created again", again, "4", "429 upload_quota_exceeded")

	b.sql("UPDATE logs SET received_at = now() - interval '24 hours 1 second' WHERE id = 1")
	b.expectUpload("a log left the period", again, "4", "202")
	b.expectUpload("full again", again, "6", "429 upload_quota_exceeded")
}

func TestUploadSizeQuota(t *testing.T) {
	b := monter(t, func(c *Config) { c.UploadQuotaSize = 3000 })
	pc := b.sender("One", "PC 1", "PC 2")
	body := func(name string, size int) string { return name + strings.Repeat("x", size-len("EVTC")-len(name)) }
	b.expectUpload("1000", pc[0], body("a", 1000), "202")
	b.expectUpload("2000", pc[1], body("b", 1000), "202")
	b.expectUpload("one byte too many", pc[0], body("c", 1001), "429 upload_quota_exceeded")
	b.expectUpload("exactly the quota", pc[0], body("d", 1000), "202")
	b.sql("UPDATE logs SET received_at = now() - interval '23 hours' WHERE id = 1")
	b.sql("UPDATE logs SET received_at = now() - interval '22 hours' WHERE id = 2")
	b.near("one log must leave", b.expectUpload("small", pc[1], body("e", 1000), "429 upload_quota_exceeded"), 3600)
	b.near("two logs must leave", b.expectUpload("large", pc[1], body("f", 1500), "429 upload_quota_exceeded"), 7200)
}

// Uploads of one account from several devices, on two instances of the server.
func TestSimultaneousUploads(t *testing.T) {
	for name, limit := range map[string]struct {
		set    func(*Config)
		refuse string
	}{
		"quota":         {func(c *Config) { c.UploadQuotaCount = 5 }, "429 upload_quota_exceeded"},
		"account queue": {func(c *Config) { c.QueueMaxPerAccount = 5 }, "429 account_queue_full"},
		"queue":         {func(c *Config) { c.QueueMaxTotal = 5 }, "503 queue_full"},
	} {
		t.Run(name, func(t *testing.T) {
			b := monter(t, func(c *Config) { c.DatabaseURL = withPool(c.DatabaseURL, parallelPool); limit.set(c) })
			second, err := openDatabase(context.Background(), b.config.DatabaseURL, b.config.DataDir)
			if err != nil {
				t.Fatal(err)
			}
			defer second.Close()
			instances := []*banc{b, {T: t, base: second, api: newAPI(second, b.config, newConverter(second, b.config))}}
			tokens := b.sender("One", "PC 1", "PC 2")
			if name == "queue" {
				tokens = append(tokens[:1], b.sender("Two", "PC")...)
			}
			var g sync.WaitGroup
			var m sync.Mutex
			results := map[string]int{}
			for i := range 20 {
				g.Go(func() {
					r, _ := instances[i%2].upload(tokens[i/2%2], fmt.Sprint("log", i))
					m.Lock()
					results[r]++
					m.Unlock()
				})
			}
			g.Wait()
			b.attendu("accepted and refused", fmt.Sprint(results["202"], results[limit.refuse]), "5 15")
			b.attendu("files", b.storedFiles(), 5)
		})
	}
}

func TestQueueLimits(t *testing.T) {
	b := monter(t, func(c *Config) { c.QueueMaxPerAccount, c.QueueMaxTotal = 2, 3 })
	one, two := b.sender("One", "PC 1", "PC 2"), b.sender("Two", "PC")[0]
	b.expectUpload("1st", one[0], "1", "202")
	b.expectUpload("2nd", one[1], "2", "202")
	b.attendu("retry", b.expectUpload("own queue full", one[0], "3", "429 account_queue_full"), 300)
	b.expectUpload("another account is not delayed", two, "4", "202")
	b.attendu("retry", b.expectUpload("whole queue full", two, "5", "503 queue_full"), 300)
	b.expectUpload("known log", two, "1", "200")
	p, err := b.file.prendre(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	b.expectUpload("still counted while converted", two, "5", "503 queue_full")
	b.file.traiter(context.Background(), p)
	b.expectUpload("one conversion later", two, "5", "202")
}

func TestQueueTurns(t *testing.T) {
	b := monter(t, nil)
	second, err := openDatabase(context.Background(), b.config.DatabaseURL, b.config.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	files := []*Converter{b.file, newConverter(second, b.config)}
	one, two, three := b.sender("One", "PC 1", "PC 2"), b.sender("Two", "PC")[0], b.sender("Three", "PC")[0]
	for i := range 5 {
		b.expectUpload("one", one[i%2], fmt.Sprint("one", i), "202") // logs 1 to 5
	}
	b.expectUpload("two", two, "two0", "202") // 6 and 7
	b.expectUpload("two", two, "two1", "202")
	order, taken := []int64{}, 0
	take := func(n int) {
		for range n {
			p, err := files[taken%2].prendre(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			taken++
			order = append(order, p.id)
		}
	}
	take(3)
	b.expectUpload("three", three, "three", "202") // 8, comes last but goes next
	take(5)
	b.attendu("order", order, []int64{1, 6, 2, 8, 7, 3, 4, 5})
	if _, err := b.file.prendre(context.Background()); err == nil {
		t.Error("nothing should be left")
	}
}

// unreadBody fails the test if the server reads it.
type unreadBody struct{ *testing.T }

func (u unreadBody) Read([]byte) (int, error) {
	u.Error("body read before the refusal")
	return 0, io.EOF
}

func TestStorage(t *testing.T) {
	b := monter(t, func(c *Config) { c.MinFreeSpace = 1000 })
	pc := b.sender("One", "PC")[0]
	free := int64(1000)
	b.interne().freeSpace = func(string) (int64, error) { return free, nil }
	b.expectUpload("at the threshold", pc, "1", "202")
	free = 999
	r := httptest.NewRequest("POST", "/api/logs", unreadBody{t})
	r.Header.Set("Authorization", "Bearer "+pc)
	w := httptest.NewRecorder()
	b.api.ServeHTTP(w, r)
	b.attendu("under the threshold", fmt.Sprintln(w.Code, w.Header().Get("Retry-After"), strings.Contains(w.Body.String(), "storage_full")), "503 1800 true\n")
	code, _ := b.appel("GET", "/api/fights", "", nil)
	b.attendu("reading", code, 200)
	code, _ = b.appel("GET", "/api/logs/1", pc, nil)
	b.attendu("following a log", code, 200)
	free = 1000
	b.expectUpload("room again", pc, "2", "202")
	if n, err := freeSpace(b.base.folder); err != nil || n <= 0 {
		t.Errorf("real free space: %d, %v", n, err)
	}
}

func TestDeviceLimit(t *testing.T) {
	b := monterComptes(t, func(c *Config) { c.MaxDevices = 3; c.DatabaseURL = withPool(c.DatabaseURL, parallelPool) })
	site := b.joueur("id-1", "Un.1111", "un@exemple.test")
	code := func() string {
		_, v := b.poster("/api/pairings", site, nil)
		return fmt.Sprint(v["code"])
	}
	exchange := func(code string) string {
		return b.demander("POST", "/api/pairings/exchange", "", map[string]string{"code": code, "device_name": "PC"})
	}
	b.createPairingCode(site, "First")
	codes := []string{}
	for range 6 {
		codes = append(codes, code())
	}
	var g sync.WaitGroup
	var m sync.Mutex
	results, refused := map[string]int{}, ""
	for _, c := range codes {
		g.Go(func() {
			r := exchange(c)
			m.Lock()
			defer m.Unlock()
			if results[r]++; r == "409 device_limit_reached" {
				refused = c
			}
		})
	}
	g.Wait()
	b.attendu("simultaneous pairings", fmt.Sprint(results["201"], results["409 device_limit_reached"]), "2 4")
	b.attendu("devices", b.scan("SELECT count(*)::text FROM tokens WHERE kind = 'device'"), 3)
	b.attendu("told before giving a code", b.demander("POST", "/api/pairings", site, nil), "409 device_limit_reached")
	b.sql("UPDATE tokens SET revoked_at = now() WHERE name = 'First'")
	b.attendu("same code, once a device is revoked", exchange(refused), 201)
	b.sql("UPDATE tokens SET expires_at = now() - interval '1 second' WHERE id = (SELECT max(id) FROM tokens)")
	b.createPairingCode(site, "Instead of the expired one")
	b.attendu("full", b.demander("POST", "/api/pairings", site, nil), "409 device_limit_reached")
}

func TestBlocking(t *testing.T) {
	b := monterComptes(t, nil)
	ctx, secret := context.Background(), b.config.AccountHashSecret
	site, pc := b.membre("id-1", "Un.1111", guilde)
	other, _ := b.membre("id-2", "Deux.2222", guilde)
	signUp := func() string {
		b.interne().emailLimit = rateLimiter{number: 100, period: time.Minute}
		b.interne().accountEmailLimit = rateLimiter{number: 100, period: time.Minute}
		c, v := b.request("id-1", "Un.1111", "new@exemple.test", guilde)
		b.interne().mailer.Wait()
		if c >= 400 {
			return fmt.Sprintf("%d %s", c, v["code"])
		}
		return fmt.Sprint(c)
	}
	email := b.scan("SELECT email FROM accounts WHERE gw2_id = 'ID-1'")
	_, v := b.poster("/api/pairings", site, nil)

	if _, err := b.base.blockAccount(ctx, secret, "Nobody.0000"); err == nil {
		t.Error("unknown name blocked")
	}
	number, err := b.base.blockAccount(ctx, secret, "Un.1111")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.base.blockAccount(ctx, secret, "Un.1111"); err == nil {
		t.Error("blocked twice")
	}
	b.attendu("upload", b.demander("POST", "/api/logs", pc, nil), "403 account_blocked")
	b.attendu("site session", b.demander("GET", "/api/account", site, nil), "403 account_blocked")
	b.attendu("pending pairing", b.demander("POST", "/api/pairings/exchange", "", map[string]any{"code": v["code"], "device_name": "PC"}), "403 invalid_code")
	b.attendu("reading stays public", b.demander("GET", "/api/fights", pc, nil), 200)
	b.attendu("sign-up", signUp(), "403 account_blocked")
	b.attendu("other account", b.demander("GET", "/api/account", other, nil), 200)
	b.attendu("unknown token", b.demander("GET", "/api/account", "x", nil), "401 invalid_token")
	// The password is checked first: a stranger learns nothing.
	b.attendu("wrong password", b.demander("POST", "/api/sessions", "", map[string]string{"email": email, "password_proof": preuveDe("wrong")}), "403 invalid_credentials")
	mails := b.smtp.nombre(email)
	b.attendu("reset asked", b.demander("POST", "/api/password-resets", "", map[string]string{"email": email}), 202)
	b.interne().mailer.Wait()
	b.attendu("no reset mail", b.smtp.nombre(email), mails)

	// Only a keyed hash is kept.
	row := b.scan("SELECT account_blocks::text FROM account_blocks")
	if strings.Contains(row, "ID-1") || strings.Contains(row, "1111") {
		t.Errorf("identity readable in the block: %s", row)
	}
	lines, err := b.base.listBlocks(ctx, secret)
	b.attendu("list", fmt.Sprint(err, len(lines), strings.HasSuffix(lines[0], "\tUn.1111")), "<nil> 1 true")

	// Deleted: still blocked, even once its row is gone, as lot 10 may do.
	if err := b.base.detachByName(ctx, "Un.1111"); err != nil {
		t.Fatal(err)
	}
	b.attendu("deleted, sign-up", signUp(), "403 account_blocked")
	b.sql("UPDATE accounts SET gw2_id = 'erased', name = NULL WHERE gw2_id = 'ID-1'")
	b.attendu("anonymous, sign-up", signUp(), "403 account_blocked")
	b.attendu("no account created", b.scan("SELECT count(*)::text FROM accounts WHERE gw2_id = 'ID-1'"), 0)
	if err := b.base.unblockAccount(ctx, secret, "Un.1111"); err == nil {
		t.Error("unblocked by a name that is gone")
	}
	if err := b.base.unblockAccount(ctx, secret, fmt.Sprint(number)); err != nil {
		t.Fatal(err)
	}
	if err := b.base.unblockAccount(ctx, secret, fmt.Sprint(number)); err == nil {
		t.Error("unblocked twice")
	}
	b.attendu("unblocked, sign-up", signUp(), 202)
	b.attendu("old device stays closed", b.demander("POST", "/api/logs", pc, nil), "401 invalid_token")

	journal := b.journal.String()
	for _, private := range []string{"Un.1111", email, accountHash(secret, "ID-1"), string(secret)} {
		if strings.Contains(journal, private) {
			t.Errorf("%q in the log", private)
		}
	}
}

// Blocked then unblocked without any deletion: the account comes back as it was.
func TestUnblockedLogin(t *testing.T) {
	b := monterComptes(t, nil)
	ctx, secret := context.Background(), b.config.AccountHashSecret
	b.joueur("id-1", "Un.1111", "un@exemple.test")
	login := func() string {
		c, v := b.signIn("un@exemple.test", "mdp")
		if c >= 400 {
			return fmt.Sprintf("%d %s", c, v["code"])
		}
		return fmt.Sprint(c)
	}
	b.attendu("before", login(), 201)
	if _, err := b.base.blockAccount(ctx, secret, "Un.1111"); err != nil {
		t.Fatal(err)
	}
	b.attendu("blocked", login(), "403 account_blocked")
	b.attendu("no session", b.scan("SELECT count(*)::text FROM tokens WHERE name <> 'Bench' AND "+activeToken), 0)
	if err := b.base.unblockAccount(ctx, secret, "Un.1111"); err != nil {
		t.Fatal(err)
	}
	b.attendu("unblocked", login(), 201)
}

// hookedBody runs a function while a log is being received.
type hookedBody struct {
	io.Reader
	hook func()
}

func (h *hookedBody) Read(p []byte) (int, error) {
	if h.hook != nil {
		h.hook()
		h.hook = nil
	}
	return h.Reader.Read(p)
}

// The body is read without any lock: with a single connection, the hook would wait forever.
func TestBlockedDuringUpload(t *testing.T) {
	b := monter(t, nil)
	pc := b.sender("One", "PC")[0]
	r := httptest.NewRequest("POST", "/api/logs", &hookedBody{strings.NewReader("EVTC1"), func() {
		if _, err := b.base.blockAccount(context.Background(), b.config.AccountHashSecret, "One"); err != nil {
			t.Error(err)
		}
	}})
	r.Header.Set("Authorization", "Bearer "+pc)
	w := httptest.NewRecorder()
	b.api.ServeHTTP(w, r)
	b.attendu("refused", fmt.Sprint(w.Code == http.StatusForbidden, strings.Contains(w.Body.String(), "account_blocked")), "true true")
	b.attendu("files", b.storedFiles(), 0)
}

func TestHashSecret(t *testing.T) {
	b := monter(t, nil)
	b.sender("One", "PC")
	ctx, secret, other := context.Background(), b.config.AccountHashSecret, []byte(strings.Repeat("other-secret", 3))
	b.attendu("no block: any secret", checkHashSecret(ctx, b.base, other), nil)
	number, err := b.base.blockAccount(ctx, secret, "One")
	if err != nil {
		t.Fatal(err)
	}
	b.attendu("same secret", checkHashSecret(ctx, b.base, secret), nil)
	if checkHashSecret(ctx, b.base, other) == nil {
		t.Error("changed secret not noticed")
	}
	b.attendu("lost secret, unblocked by number", b.base.unblockAccount(ctx, other, fmt.Sprint(number)), nil)
	b.attendu("starts again", checkHashSecret(ctx, b.base, other), nil)

	// Settings: the server refuses to start without a real secret.
	file := filepath.Join(t.TempDir(), "secret")
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("ACCOUNT_HASH_SECRET_FILE", file)
	for content, ok := range map[string]bool{"": false, strings.Repeat("s", minHashSecret-1) + "\n": false, strings.Repeat("s", minHashSecret) + "\n": true} {
		os.WriteFile(file, []byte(content), 0o600)
		c, err := readConfig()
		b.attendu(fmt.Sprintf("secret of %d bytes", len(content)), err == nil, ok)
		if ok {
			b.attendu("trimmed", len(c.AccountHashSecret), minHashSecret)
			b.attendu("defaults", fmt.Sprint(c.UploadQuotaCount, c.UploadQuotaSize>>20, c.UploadQuotaPeriod, c.MaxDevices, c.QueueMaxPerAccount, c.QueueMaxTotal, c.MinFreeSpace>>30), "300 2048 24h0m0s 5 300 2000 20")
		}
	}
	os.Remove(file)
	if _, err := readConfig(); err == nil {
		t.Error("missing secret file accepted")
	}
	t.Setenv("ACCOUNT_HASH_SECRET_FILE", "")
	if _, err := readConfig(); err == nil {
		t.Error("missing secret accepted")
	}
	t.Setenv("ACCOUNT_HASH_SECRET", strings.Repeat("s", minHashSecret))
	t.Setenv("UPLOAD_QUOTA_SIZE_MB", "63")
	if _, err := readConfig(); err == nil {
		t.Error("quota smaller than a log accepted")
	}
}
