package config

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

type Config struct {
	DBHost         string
	DBPort         int
	DBUser         string
	DBPassword     string
	DBName         string
	RedisHost      string
	RedisPort      int
	RedisPassword  string
	EncryptionKey  string
	SessionSecret  string
	LogLevel       string
	APIPort        int
	Environment    string
	AllowedOrigins string
	// SNMPMaxRepetitions is how many values one GETBULK asks an OLT for.
	SNMPMaxRepetitions int
	// WAMediaDir is where attachments from WhatsApp are written.
	WAMediaDir string
	// WASendIntervalMS is the gap left between two outgoing messages. Emptying
	// the queue at full speed is what gets an unofficial number flagged.
	WASendIntervalMS int
	// WADrainIntervalSeconds is how often the outbox is swept even when no Redis
	// announcement arrived, so a lost announcement costs latency, not a reply.
	WADrainIntervalSeconds int
	// WAMediaRetentionDays is how long an attachment is kept on disk.
	WAMediaRetentionDays int
	// WACallAccounts is a comma-separated list of the WhatsApp account labels
	// whose voice calls ring the CS browsers. Empty leaves every number's calls
	// to its phone: the call hook declines what nobody answers, so it must be
	// turned on per number, a spare number first.
	WACallAccounts string
	// FirebaseServiceAccountJSONB64 is the base64-encoded Firebase service
	// account key behind pushes and custom tokens. Empty means Firebase is not
	// configured yet — cmd/api must still start normally (see
	// internal/firebaseapp.New).
	FirebaseServiceAccountJSONB64 string
	// ACSCWMPPort is where acsd listens for CPEs. Deliberately not 7547.
	ACSCWMPPort int
	// ACSBootstrapUsername and ACSBootstrapPassword are the shared credential
	// a CPE first informs with, before acsd gives it its own.
	ACSBootstrapUsername string
	ACSBootstrapPassword string
	// ACSCRAllowedCIDRs are the only networks acsd sends Connection Requests to.
	ACSCRAllowedCIDRs []string
	// ACSSourceCIDRs are the only networks CPEs may inform from.
	ACSSourceCIDRs []string
}

// defaults are what an installation runs on when the environment says nothing.
// Everything without one — the passwords, the keys — is required, and
// validateConfig refuses a process that starts without them.
var defaults = map[string]interface{}{
	"DB_HOST":                   "localhost",
	"DB_PORT":                   5432,
	"DB_USER":                   "tikman",
	"DB_NAME":                   "tikman",
	"REDIS_HOST":                "localhost",
	"REDIS_PORT":                6379,
	"LOG_LEVEL":                 "info",
	"API_PORT":                  8080,
	"ENVIRONMENT":               "development",
	"ALLOWED_ORIGINS":           "http://localhost:3000",
	"SNMP_MAX_REPETITIONS":      10,
	"WA_MEDIA_DIR":              "/data/cs-media",
	"WA_SEND_INTERVAL_MS":       1200,
	"WA_DRAIN_INTERVAL_SECONDS": 30,
	"WA_MEDIA_RETENTION_DAYS":   90,
	"ACS_CWMP_PORT":             47391,
}

func Load() (*Config, error) {
	for key, value := range defaults {
		viper.SetDefault(key, value)
	}

	viper.AutomaticEnv()

	cfg := &Config{
		DBHost:         viper.GetString("DB_HOST"),
		DBPort:         viper.GetInt("DB_PORT"),
		DBUser:         viper.GetString("DB_USER"),
		DBPassword:     viper.GetString("DB_PASSWORD"),
		DBName:         viper.GetString("DB_NAME"),
		RedisHost:      viper.GetString("REDIS_HOST"),
		RedisPort:      viper.GetInt("REDIS_PORT"),
		RedisPassword:  viper.GetString("REDIS_PASSWORD"),
		EncryptionKey:  viper.GetString("ENCRYPTION_KEY"),
		SessionSecret:  viper.GetString("SESSION_SECRET"),
		LogLevel:       viper.GetString("LOG_LEVEL"),
		APIPort:        viper.GetInt("API_PORT"),
		Environment:    viper.GetString("ENVIRONMENT"),
		AllowedOrigins: viper.GetString("ALLOWED_ORIGINS"),

		SNMPMaxRepetitions: viper.GetInt("SNMP_MAX_REPETITIONS"),

		WAMediaDir:             viper.GetString("WA_MEDIA_DIR"),
		WASendIntervalMS:       viper.GetInt("WA_SEND_INTERVAL_MS"),
		WADrainIntervalSeconds: viper.GetInt("WA_DRAIN_INTERVAL_SECONDS"),
		WAMediaRetentionDays:   viper.GetInt("WA_MEDIA_RETENTION_DAYS"),
		WACallAccounts:         viper.GetString("WA_CALL_ACCOUNTS"),

		FirebaseServiceAccountJSONB64: viper.GetString("FIREBASE_SERVICE_ACCOUNT_JSON_B64"),

		ACSCWMPPort:          viper.GetInt("ACS_CWMP_PORT"),
		ACSBootstrapUsername: viper.GetString("ACS_BOOTSTRAP_USERNAME"),
		ACSBootstrapPassword: viper.GetString("ACS_BOOTSTRAP_PASSWORD"),
		ACSCRAllowedCIDRs:    splitList(viper.GetString("ACS_CR_ALLOWED_CIDRS")),
		ACSSourceCIDRs:       splitList(viper.GetString("ACS_SOURCE_CIDRS")),
	}

	if err := validateConfig(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

func validateConfig(cfg *Config) error {
	if cfg.DBPassword == "" {
		return fmt.Errorf("DB_PASSWORD is required")
	}
	if cfg.EncryptionKey == "" {
		return fmt.Errorf("ENCRYPTION_KEY is required")
	}
	if len(cfg.EncryptionKey) != 32 {
		return fmt.Errorf("ENCRYPTION_KEY must be 32 bytes")
	}
	if cfg.SessionSecret == "" {
		return fmt.Errorf("SESSION_SECRET is required")
	}
	return nil
}

// splitList reads a comma-separated setting, dropping empty items.
func splitList(raw string) []string {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}
