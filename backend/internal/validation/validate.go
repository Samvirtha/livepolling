// Package validation holds all server-side input rules. Handlers must call
// these before touching the database; client input is never trusted.
package validation

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	MinQuestionLen = 3
	MaxQuestionLen = 200
	MinOptions     = 2
	MaxOptions     = 8
	MinOptionLen   = 1
	MaxOptionLen   = 100
	MinPasswordLen = 8
	MaxPasswordLen = 72 // bcrypt only reads the first 72 bytes, so anything longer is a lie
)

var (
	ErrEmail      = errors.New("must be a valid email address")
	ErrPassword   = fmt.Errorf("must be %d-%d characters", MinPasswordLen, MaxPasswordLen)
	ErrQuestion   = fmt.Errorf("question must be %d-%d characters", MinQuestionLen, MaxQuestionLen)
	ErrOptions    = fmt.Errorf("must have between %d and %d options", MinOptions, MaxOptions)
	ErrOptionText = fmt.Errorf("each option must be %d-%d characters", MinOptionLen, MaxOptionLen)
	ErrDupOption  = errors.New("options must be unique (case-insensitive)")
	ErrExpiry     = errors.New("expiry must be in the future and at most 30 days away")
	ErrOptionIdx  = errors.New("option index out of range")
)

// emailRe is deliberately simple: local@domain.tld with no whitespace.
// Full RFC 5322 validation is not worth the complexity for this app.
var emailRe = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

func ValidateEmail(email string) error {
	if !emailRe.MatchString(strings.TrimSpace(email)) {
		return ErrEmail
	}
	return nil
}

func ValidatePassword(pw string) error {
	if len(pw) < MinPasswordLen || len(pw) > MaxPasswordLen {
		return ErrPassword
	}
	return nil
}

// CleanOptions trims each option and enforces count, length and uniqueness.
// It returns the cleaned slice so handlers persist trimmed values.
func CleanOptions(options []string) ([]string, error) {
	if len(options) < MinOptions || len(options) > MaxOptions {
		return nil, ErrOptions
	}
	cleaned := make([]string, 0, len(options))
	seen := make(map[string]bool, len(options))
	for _, o := range options {
		o = strings.TrimSpace(o)
		if len(o) < MinOptionLen || len(o) > MaxOptionLen {
			return nil, ErrOptionText
		}
		key := strings.ToLower(o)
		if seen[key] {
			return nil, ErrDupOption
		}
		seen[key] = true
		cleaned = append(cleaned, o)
	}
	return cleaned, nil
}

func ValidateQuestion(q string) (string, error) {
	q = strings.TrimSpace(q)
	if len(q) < MinQuestionLen || len(q) > MaxQuestionLen {
		return "", ErrQuestion
	}
	return q, nil
}

// ValidateExpiry allows nil (never expires) or a future timestamp within bounds.
func ValidateExpiry(expiresAt *time.Time, now time.Time) error {
	if expiresAt == nil {
		return nil
	}
	if expiresAt.Before(now) || expiresAt.After(now.Add(30*24*time.Hour)) {
		return ErrExpiry
	}
	return nil
}

// ValidateOptionIndex ensures a vote targets an existing option.
func ValidateOptionIndex(idx, numOptions int) error {
	if idx < 0 || idx >= numOptions {
		return ErrOptionIdx
	}
	return nil
}
