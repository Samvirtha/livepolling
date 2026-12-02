package handlers

import (
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// idFromHex parses a hex object id, returning the zero ObjectID for
// malformed input (callers validate with IsZero before using it).
func idFromHex(hex string) primitive.ObjectID {
	oid, err := primitive.ObjectIDFromHex(hex)
	if err != nil {
		return primitive.NilObjectID
	}
	return oid
}

// countsTotal sums per-option counts into a total.
func countsTotal(counts map[string]int64) int64 {
	var total int64
	for _, n := range counts {
		total += n
	}
	return total
}
