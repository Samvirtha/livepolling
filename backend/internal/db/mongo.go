// Package db wraps MongoDB connection setup and index creation.
package db

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"livepolling/backend/internal/models"
)

// Connect creates a Mongo client. mongo.Connect does not dial eagerly,
// so we ping explicitly and fail fast if the database is unreachable.
func Connect(ctx context.Context, uri string) (*mongo.Client, error) {
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx, nil); err != nil {
		return nil, err
	}
	return client, nil
}

// DB is the app's handle on one Mongo database, with typed accessors per
// collection so handlers never build collection names inline.
type DB struct {
	database *mongo.Database
}

func New(name string, client *mongo.Client) *DB {
	return &DB{database: client.Database(name)}
}

func (d *DB) Raw() *mongo.Database { return d.database }

func (d *DB) users() *mongo.Collection { return d.database.Collection(models.ColUsers) }
func (d *DB) polls() *mongo.Collection { return d.database.Collection(models.ColPolls) }
func (d *DB) votes() *mongo.Collection { return d.database.Collection(models.ColVotes) }

// EnsureIndexes creates the constraints that make the data model correct:
//   - unique email on users (no duplicate accounts)
//   - unique (poll_id, voter_id) on votes (one vote per voter, enforced by DB)
//   - (poll_id, created_at) on votes for cheap per-poll reads and timelines
func (d *DB) EnsureIndexes(ctx context.Context) error {
	_, err := d.database.Collection(models.ColUsers).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "email", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		return err
	}

	_, err = d.database.Collection(models.ColVotes).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "poll_id", Value: 1},
				{Key: "voter_id", Value: 1},
			},
			Options: options.Index().SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "poll_id", Value: 1},
				{Key: "created_at", Value: 1},
			},
		},
	})
	return err
}
