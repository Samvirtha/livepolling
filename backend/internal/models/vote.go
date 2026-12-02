package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

// Vote is one ballot. The unique compound index on (poll_id, voter_id)
// makes double-voting impossible at the database level — the code only
// interprets the resulting duplicate-key error as HTTP 409.
type Vote struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	PollID      primitive.ObjectID `bson:"poll_id"       json:"-"`
	OptionIndex int                `bson:"option_index"  json:"option_index"`
	VoterID     string             `bson:"voter_id"      json:"-"`
	CreatedAt   time.Time          `bson:"created_at"    json:"created_at"`
}
