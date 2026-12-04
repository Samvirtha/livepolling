package db

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"livepolling/backend/internal/models"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrInvalidID = errors.New("invalid id")
)

// GetPoll fetches one poll by hex id. Returns ErrInvalidID for malformed ids
// and ErrNotFound when the poll does not exist.
func (d *DB) GetPoll(ctx context.Context, idHex string) (*models.Poll, error) {
	oid, err := primitive.ObjectIDFromHex(idHex)
	if err != nil {
		return nil, ErrInvalidID
	}
	var p models.Poll
	err = d.polls().FindOne(ctx, bson.M{"_id": oid}).Decode(&p)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// CountsByPoll aggregates votes per option for a single poll. This is the
// function Redis falls back to when its counters are missing or flushed.
func (d *DB) CountsByPoll(ctx context.Context, pollID string) (map[int]int64, error) {
	oid, err := primitive.ObjectIDFromHex(pollID)
	if err != nil {
		return nil, err
	}
	cursor, err := d.votes().Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"poll_id": oid}}},
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: "$option_index"},
			{Key: "n", Value: bson.M{"$sum": 1}},
		}}},
	})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	out := map[int]int64{}
	for cursor.Next(ctx) {
		var row struct {
			Option int   `bson:"_id"`
			N      int64 `bson:"n"`
		}
		if err := cursor.Decode(&row); err != nil {
			return nil, err
		}
		out[row.Option] = row.N
	}
	return out, cursor.Err()
}

// CountsForPolls returns per-option counts for many polls in one aggregation
// (used by the dashboard listing).
func (d *DB) CountsForPolls(ctx context.Context, ids []primitive.ObjectID) (map[string]map[int]int64, error) {
	if len(ids) == 0 {
		return map[string]map[int]int64{}, nil
	}
	out := make(map[string]map[int]int64, len(ids))
	for _, id := range ids {
		out[id.Hex()] = map[int]int64{}
	}

	cursor, err := d.votes().Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"poll_id": bson.M{"$in": ids}}}},
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: bson.D{
				{Key: "poll_id", Value: "$poll_id"},
				{Key: "option", Value: "$option_index"},
			}},
			{Key: "n", Value: bson.M{"$sum": 1}},
		}}},
	})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		var row struct {
			ID struct {
				PollID primitive.ObjectID `bson:"poll_id"`
				Option int                `bson:"option"`
			} `bson:"_id"`
			N int64 `bson:"n"`
		}
		if err := cursor.Decode(&row); err != nil {
			return nil, err
		}
		out[row.ID.PollID.Hex()][row.ID.Option] = row.N
	}
	return out, cursor.Err()
}

// Timeline buckets votes into one-minute slots (ISO minute strings) so the
// frontend can draw a votes-over-time chart without a date library.
func (d *DB) Timeline(ctx context.Context, pollID string) ([]TimelinePoint, error) {
	oid, err := primitive.ObjectIDFromHex(pollID)
	if err != nil {
		return nil, err
	}
	cursor, err := d.votes().Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"poll_id": oid}}},
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: bson.M{
				"$dateToString": bson.M{"format": "%Y-%m-%dT%H:%M:00Z", "date": "$created_at"},
			}},
			{Key: "n", Value: bson.M{"$sum": 1}},
		}}},
		{{Key: "$sort", Value: bson.M{"_id": 1}}},
	})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var out []TimelinePoint
	for cursor.Next(ctx) {
		var row struct {
			Minute string `bson:"_id"`
			N      int64  `bson:"n"`
		}
		if err := cursor.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, TimelinePoint{Minute: row.Minute, Count: row.N})
	}
	return out, cursor.Err()
}

type TimelinePoint struct {
	Minute string `json:"minute"`
	Count  int64  `json:"count"`
}

// --- basic CRUD helpers used by handlers ---

func (d *DB) InsertPoll(ctx context.Context, p *models.Poll) error {
	p.CreatedAt = time.Now().UTC()
	res, err := d.polls().InsertOne(ctx, p)
	if err != nil {
		return err
	}
	p.ID = res.InsertedID.(primitive.ObjectID)
	return nil
}

func (d *DB) PollsByOwner(ctx context.Context, userID primitive.ObjectID) ([]models.Poll, error) {
	opts := options.Find().SetSort(bson.M{"created_at": -1})
	cursor, err := d.polls().Find(ctx, bson.M{"user_id": userID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var out []models.Poll
	if err := cursor.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (d *DB) ClosePoll(ctx context.Context, idHex string) error {
	oid, err := primitive.ObjectIDFromHex(idHex)
	if err != nil {
		return ErrInvalidID
	}
	res, err := d.polls().UpdateOne(ctx, bson.M{"_id": oid}, bson.M{"$set": bson.M{"closed": true}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (d *DB) DeletePoll(ctx context.Context, id primitive.ObjectID) error {
	if _, err := d.polls().DeleteOne(ctx, bson.M{"_id": id}); err != nil {
		return err
	}
	_, err := d.votes().DeleteMany(ctx, bson.M{"poll_id": id})
	return err
}

func (d *DB) InsertVote(ctx context.Context, v *models.Vote) error {
	v.CreatedAt = time.Now().UTC()
	_, err := d.votes().InsertOne(ctx, v)
	return err
}

// VotesForPoll returns every vote ordered by time (used for CSV export).
func (d *DB) VotesForPoll(ctx context.Context, pollID primitive.ObjectID) ([]models.Vote, error) {
	opts := options.Find().SetSort(bson.M{"created_at": 1})
	cursor, err := d.votes().Find(ctx, bson.M{"poll_id": pollID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var out []models.Vote
	if err := cursor.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// CreateUser inserts a user; a duplicate email surfaces as mongo.ErrNoDocuments? No:
// the unique index makes the driver return a DuplicateKeyError, checked by handlers.
func (d *DB) CreateUser(ctx context.Context, u *models.User) error {
	u.CreatedAt = time.Now().UTC()
	res, err := d.users().InsertOne(ctx, u)
	if err != nil {
		return err
	}
	u.ID = res.InsertedID.(primitive.ObjectID)
	return nil
}

func (d *DB) UserByEmail(ctx context.Context, email string) (*models.User, error) {
	var u models.User
	err := d.users().FindOne(ctx, bson.M{"email": email}).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (d *DB) UserByID(ctx context.Context, id primitive.ObjectID) (*models.User, error) {
	var u models.User
	err := d.users().FindOne(ctx, bson.M{"_id": id}).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}
