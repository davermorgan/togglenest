package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
)

// The record of what operators did (ADR 0029).

type actionDoc struct {
	ID         string    `bson:"_id"`
	OperatorID string    `bson:"operatorId"`
	Name       string    `bson:"action"`
	TargetType string    `bson:"targetType"`
	TargetID   string    `bson:"targetId"`
	Reason     string    `bson:"reason,omitempty"`
	At         time.Time `bson:"at"`
}

// record saves an action, in the transaction that makes the change.
func (s *Store) record(ctx context.Context, a accounts.Action) error {
	_, err := s.actions.InsertOne(ctx, actionDoc{
		ID: a.ID.String(), OperatorID: a.OperatorID, Name: string(a.Name),
		TargetType: a.Target.Type, TargetID: a.Target.ID, Reason: a.Reason, At: a.At,
	})
	return err
}

func (s *Store) Actions(ctx context.Context, limit int, cursor string) (accounts.Page[accounts.RecordedAction], error) {
	none := accounts.Page[accounts.RecordedAction]{}
	filter := bson.M{}
	if cursor != "" {
		at, id, err := decodeCursor(cursor)
		if err != nil {
			return none, accounts.ErrInvalidCursor
		}
		filter = bson.M{"$or": bson.A{
			bson.M{"at": bson.M{"$lt": at}},
			bson.M{"at": at, "_id": bson.M{"$lt": id}},
		}}
	}
	cur, err := s.actions.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "at", Value: -1}, {Key: "_id", Value: -1}}).
		SetLimit(int64(limit)+1))
	if err != nil {
		return none, err
	}
	var docs []actionDoc
	if err := cur.All(ctx, &docs); err != nil {
		return none, err
	}
	page := accounts.Page[accounts.RecordedAction]{Items: []accounts.RecordedAction{}}
	if len(docs) > limit {
		docs = docs[:limit]
		last := docs[limit-1]
		page.NextCursor = encodeCursor(last.At, last.ID)
	}
	ids := make([]string, len(docs))
	for i, d := range docs {
		ids[i] = d.OperatorID
	}
	names, err := s.displayNames(ctx, ids)
	if err != nil {
		return none, err
	}
	for _, d := range docs {
		id, err := uuid.Parse(d.ID)
		if err != nil {
			return none, fmt.Errorf("operator action's ID %q: %w", d.ID, err)
		}
		page.Items = append(page.Items, accounts.RecordedAction{
			Action: accounts.Action{
				ID: id, OperatorID: d.OperatorID, Name: accounts.ActionName(d.Name),
				Target: accounts.Target{Type: d.TargetType, ID: d.TargetID}, Reason: d.Reason, At: d.At,
			},
			OperatorName: names[d.OperatorID],
		})
	}
	return page, nil
}
