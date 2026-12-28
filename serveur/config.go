package main

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config comes from the environment variables, described in LISEZMOI.md.
type Config struct {
	ListenAddr    string
	DataDir       string
	Origins       []string
	EICommand     []string
	EITimeout     time.Duration
	MaxAttempts   int
	RetryDelay    time.Duration
	MaxSize       int64
	MaxRawSize    int64
	UploadsPerMin int
	Tolerance     time.Duration
	Lease         time.Duration

	DatabaseURL    string // PostgreSQL address, password included: never print it
	GW2API         string
	SiteDuration   time.Duration
	DeviceDuration time.Duration
	RequestsPerIP  int
	Proxies        []netip.Prefix
	SMTP           SMTPConfig

	// Safeguards against abuse, see safeguards.go.
	UploadQuotaCount   int
	UploadQuotaSize    int64
	UploadQuotaPeriod  time.Duration
	MaxDevices         int
	QueueMaxPerAccount int
	QueueMaxTotal      int
	MinFreeSpace       int64
	AccountHashSecret  []byte // never log it

	InitialAccount *InitialAccount // nil unless configured, see initial_account.go
}

// envList reads comma-separated values.
func envList(name string) (l []string) {
	for _, v := range strings.Split(os.Getenv(name), ",") {
		if v = strings.TrimSpace(v); v != "" {
			l = append(l, v)
		}
	}
	return
}

func readConfig() (Config, error) {
	var invalid error
	text := func(name, fallback string) string {
		if v := os.Getenv(name); v != "" {
			return v
		}
		return fallback
	}
	integer := func(name string, fallback int) int {
		v := os.Getenv(name)
		if v == "" {
			return fallback
		}
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			invalid = fmt.Errorf("%s : nombre entier positif attendu", name)
		}
		return n
	}
	c := Config{
		ListenAddr:     text("LISTEN_ADDR", "127.0.0.1:8787"),
		DataDir:        text("DATA_DIR", "donnees"),
		EICommand:      strings.Fields(text("EI_COMMAND", "dotnet /opt/ei/GuildWars2EliteInsights-CLI.dll")),
		EITimeout:      time.Duration(integer("EI_TIMEOUT_SECONDS", 300)) * time.Second,
		MaxAttempts:    integer("EI_MAX_ATTEMPTS", 3),
		RetryDelay:     time.Duration(integer("EI_RETRY_SECONDS", 30)) * time.Second,
		MaxSize:        int64(integer("LOG_MAX_SIZE_MB", 64)) << 20,
		MaxRawSize:     int64(integer("LOG_MAX_RAW_SIZE_MB", 512)) << 20,
		UploadsPerMin:  integer("LOG_UPLOADS_PER_MINUTE", 60),
		Tolerance:      time.Duration(integer("FIGHT_TOLERANCE_SECONDS", 10)) * time.Second,
		Lease:          time.Minute,
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		GW2API:         strings.TrimSuffix(text("GW2_API_URL", "https://api.guildwars2.com"), "/"),
		SiteDuration:   time.Duration(integer("SITE_TOKEN_DAYS", 30)) * 24 * time.Hour,
		DeviceDuration: time.Duration(integer("DEVICE_TOKEN_DAYS", 30)) * 24 * time.Hour,
		RequestsPerIP:  integer("REQUESTS_PER_MINUTE", 20),

		UploadQuotaCount:   integer("UPLOAD_QUOTA_COUNT", 300),
		UploadQuotaSize:    int64(integer("UPLOAD_QUOTA_SIZE_MB", 2048)) << 20,
		UploadQuotaPeriod:  time.Duration(integer("UPLOAD_QUOTA_HOURS", 24)) * time.Hour,
		MaxDevices:         integer("MAX_DEVICES", 5),
		QueueMaxPerAccount: integer("QUEUE_MAX_PER_ACCOUNT", 300),
		QueueMaxTotal:      integer("QUEUE_MAX_TOTAL", 2000),
		MinFreeSpace:       int64(integer("MIN_FREE_SPACE_GB", 20)) << 30,
		AccountHashSecret:  []byte(strings.TrimSpace(os.Getenv("ACCOUNT_HASH_SECRET"))),
	}
	for _, o := range envList("ALLOWED_ORIGINS") {
		c.Origins = append(c.Origins, strings.TrimSuffix(o, "/"))
	}
	// The site calls the API from its own address: SITE_URL is enough for it.
	if site := os.Getenv("SITE_URL"); len(c.Origins) == 0 && site != "" {
		origin, err := siteOrigin(site)
		if err != nil {
			invalid = err
		} else {
			c.Origins = []string{origin}
		}
	}
	for _, p := range envList("TRUSTED_PROXIES") {
		network, err := netip.ParsePrefix(p)
		if err != nil {
			invalid = errors.New("TRUSTED_PROXIES : réseaux attendus, comme 10.42.0.0/16")
		}
		c.Proxies = append(c.Proxies, network)
	}
	if f := os.Getenv("DATABASE_URL_FILE"); f != "" {
		content, err := os.ReadFile(f)
		if err != nil {
			return c, fmt.Errorf("DATABASE_URL_FILE : %w", err)
		}
		c.DatabaseURL = strings.TrimSpace(string(content))
	}
	if f := os.Getenv("ACCOUNT_HASH_SECRET_FILE"); f != "" {
		content, err := os.ReadFile(f)
		if err != nil {
			return c, fmt.Errorf("ACCOUNT_HASH_SECRET_FILE : %w", err)
		}
		c.AccountHashSecret = []byte(strings.TrimSpace(string(content)))
	}
	if f := os.Getenv("INITIAL_ACCOUNT_FILE"); f != "" {
		content, err := os.ReadFile(f)
		if err != nil {
			return c, fmt.Errorf("INITIAL_ACCOUNT_FILE : %w", err)
		}
		c.InitialAccount = parseInitialAccount(string(content))
	}
	var errSMTP error
	c.SMTP, errSMTP = readSMTPConfig(integer("SMTP_PORT", 587))
	invalid = errors.Join(invalid, errSMTP)
	if invalid == nil && c.DatabaseURL == "" {
		invalid = errors.New("DATABASE_URL ou DATABASE_URL_FILE est nécessaire")
	}
	// Without it, blocked accounts would not be recognized.
	if invalid == nil && len(c.AccountHashSecret) < minHashSecret {
		invalid = fmt.Errorf("ACCOUNT_HASH_SECRET_FILE ou ACCOUNT_HASH_SECRET est nécessaire : %d caractères tirés au hasard, au moins", minHashSecret)
	}
	if invalid == nil && c.UploadQuotaSize < c.MaxSize {
		invalid = errors.New("UPLOAD_QUOTA_SIZE_MB ne peut pas être inférieur à LOG_MAX_SIZE_MB")
	}
	if invalid == nil && len(c.EICommand) == 0 {
		invalid = fmt.Errorf("EI_COMMAND est vide")
	}
	if invalid != nil {
		return c, invalid
	}
	// EI is run from another directory: paths must be absolute.
	var err error
	c.DataDir, err = filepath.Abs(c.DataDir)
	return c, err
}
