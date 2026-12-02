package handlers

import (
	"golang.org/x/crypto/bcrypt"
)

// hashPassword uses bcrypt's default cost (10): strong enough, fast enough.
func hashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

func passwordMatches(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}
