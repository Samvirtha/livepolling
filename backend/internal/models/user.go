package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Collection names — single source of truth used by db and handlers.
const (
	ColUsers = "users"
	ColPolls = "polls"
	ColVotes = "votes"
)

type User struct {
	ID           primitive.ObjectID `bson:"_id,omitempty"  json:"id"`
	Email        string             `bson:"email"          json:"email"`
	PasswordHash string             `bson:"password_hash"  json:"-"` // never leaves the API
	CreatedAt    time.Time          `bson:"created_at"     json:"created_at"`
}
