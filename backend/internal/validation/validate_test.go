package validation

import (
	"errors"
	"testing"
	"time"
)

func TestValidateEmail(t *testing.T) {
	cases := map[string]bool{
		"a@b.co":                   true,
		"user.name+tag@example.io": true,
		"":                         false,
		"no-at-sign":               false,
		"two@@ats":                 false,
		"space s@x.com":            false,
		"@nolocal.com":             false,
		"nodot@domain":             false,
	}
	for email, want := range cases {
		err := ValidateEmail(email)
		if (err == nil) != want {
			t.Errorf("ValidateEmail(%q) = %v, want valid=%v", email, err, want)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("short"); err == nil {
		t.Error("7-char password should fail")
	}
	if err := ValidatePassword("8chars!!"); err != nil {
		t.Errorf("8-char password should pass: %v", err)
	}
	long := make([]byte, 73)
	for i := range long {
		long[i] = 'a'
	}
	if err := ValidatePassword(string(long)); err == nil {
		t.Error("73-char password should fail (bcrypt 72-byte limit)")
	}
}

func TestValidateQuestion(t *testing.T) {
	if _, err := ValidateQuestion("ab"); err == nil {
		t.Error("2-char question should fail")
	}
	got, err := ValidateQuestion("  What is your favourite editor?  ")
	if err != nil {
		t.Fatalf("valid question failed: %v", err)
	}
	if got != "What is your favourite editor?" {
		t.Errorf("question should be trimmed, got %q", got)
	}
	long := make([]byte, 201)
	for i := range long {
		long[i] = 'q'
	}
	if _, err := ValidateQuestion(string(long)); err == nil {
		t.Error("201-char question should fail")
	}
}

func TestCleanOptions(t *testing.T) {
	// too few
	if _, err := CleanOptions([]string{"only one"}); !errors.Is(err, ErrOptions) {
		t.Errorf("1 option: got %v, want ErrOptions", err)
	}
	// too many
	eight := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	if _, err := CleanOptions(append(eight, "i")); !errors.Is(err, ErrOptions) {
		t.Errorf("9 options: got %v, want ErrOptions", err)
	}
	// duplicates (case-insensitive, after trim)
	if _, err := CleanOptions([]string{"Go", " go ", "Rust"}); !errors.Is(err, ErrDupOption) {
		t.Errorf("dup options: got %v, want ErrDupOption", err)
	}
	// empty after trim
	if _, err := CleanOptions([]string{"Go", "   "}); !errors.Is(err, ErrOptionText) {
		t.Errorf("blank option: got %v, want ErrOptionText", err)
	}
	// happy path returns trimmed values
	got, err := CleanOptions([]string{" Vim ", "Emacs"})
	if err != nil {
		t.Fatalf("valid options failed: %v", err)
	}
	if got[0] != "Vim" || got[1] != "Emacs" {
		t.Errorf("options not cleaned: %v", got)
	}
}

func TestValidateExpiry(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	if err := ValidateExpiry(nil, now); err != nil {
		t.Errorf("nil expiry should be allowed: %v", err)
	}
	in2h := now.Add(2 * time.Hour)
	if err := ValidateExpiry(&in2h, now); err != nil {
		t.Errorf("future expiry should pass: %v", err)
	}
	past := now.Add(-time.Hour)
	if err := ValidateExpiry(&past, now); !errors.Is(err, ErrExpiry) {
		t.Errorf("past expiry: got %v, want ErrExpiry", err)
	}
	tooFar := now.Add(31 * 24 * time.Hour)
	if err := ValidateExpiry(&tooFar, now); !errors.Is(err, ErrExpiry) {
		t.Errorf("31-day expiry: got %v, want ErrExpiry", err)
	}
}

func TestValidateOptionIndex(t *testing.T) {
	if err := ValidateOptionIndex(0, 3); err != nil {
		t.Errorf("index 0 of 3 should pass: %v", err)
	}
	if err := ValidateOptionIndex(2, 3); err != nil {
		t.Errorf("index 2 of 3 should pass: %v", err)
	}
	if err := ValidateOptionIndex(3, 3); !errors.Is(err, ErrOptionIdx) {
		t.Errorf("index 3 of 3: got %v, want ErrOptionIdx", err)
	}
	if err := ValidateOptionIndex(-1, 3); !errors.Is(err, ErrOptionIdx) {
		t.Errorf("negative index: got %v, want ErrOptionIdx", err)
	}
}
