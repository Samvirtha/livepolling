// Package config loads all runtime configuration from environment
// variables so the same binary works locally, in Docker, and on a PaaS.
package config

import (
	"log"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port        string
	MongoURI    string
	MongoDB     string
	RedisURL    string
	JWTSecret   string
	CORSOrigins []string

	JWTExpire       time.Duration
	RateLimitPerMin int
	MaxExpiryDays   int
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getint(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
		log.Printf("config: invalid integer for %s=%q, using default %d", key, v, def)
	}
	return def
}

// Load reads configuration from the environment with dev-friendly defaults.
// JWT_SECRET has no safe default in production: a random value would log
// everyone out on every restart, so we warn loudly and use a dev-only value.
func Load() *Config {
	cfg := &Config{
		Port:        getenv("PORT", "8080"),
		MongoURI:    getenv("MONGO_URI", "mongodb://localhost:27017"),
		MongoDB:     getenv("MONGO_DB", "livepolling"),
		RedisURL:    getenv("REDIS_URL", "redis://localhost:6379"),
		JWTSecret:   os.Getenv("JWT_SECRET"),
		CORSOrigins: splitOrigins(os.Getenv("CORS_ORIGIN")),

		JWTExpire:       24 * time.Hour,
		RateLimitPerMin: getint("RATE_LIMIT_VOTES_PER_MIN", 30),
		MaxExpiryDays:   30,
	}
	if cfg.JWTSecret == "" {
		cfg.JWTSecret = "dev-only-secret-change-me"
		log.Println("WARNING: JWT_SECRET not set; using insecure dev default. Set JWT_SECRET in production!")
	}
	if len(cfg.CORSOrigins) == 0 {
		cfg.CORSOrigins = []string{"http://localhost:5173", "http://localhost:3000"}
	}
	return cfg
}

func splitOrigins(v string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(v); i++ {
		if i == len(v) || v[i] == ',' {
			s := trimSpace(v[start:i])
			if s != "" {
				out = append(out, s)
			}
			start = i + 1
		}
	}
	return out
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}
