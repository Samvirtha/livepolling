package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Poll is the source of truth for poll metadata. Live counts live in Redis
// and can always be rebuilt from the votes collection (see redisx.RebuildCounts).
type Poll struct {
	ID        primitive.ObjectID `bson:"_id,omitempty"  json:"id"`
	UserID    primitive.ObjectID `bson:"user_id"        json:"-"`
	Question  string             `bson:"question"       json:"question"`
	Options   []Option           `bson:"options"        json:"options"`
	CreatedAt time.Time          `bson:"created_at"     json:"created_at"`
	ExpiresAt *time.Time         `bson:"expires_at,omitempty" json:"expires_at,omitempty"`
	Closed    bool               `bson:"closed"         json:"closed"`
}

type Option struct {
	Index int    `bson:"index" json:"index"`
	Label string `bson:"label" json:"label"`
}

// IsClosed reports whether the poll can no longer accept votes, either
// because the owner closed it or because it expired.
func (p *Poll) IsClosed(now time.Time) bool {
	if p.Closed {
		return true
	}
	return p.ExpiresAt != nil && now.After(*p.ExpiresAt)
}
