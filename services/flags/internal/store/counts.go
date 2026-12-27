package store

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/davermorgan/togglenest/services/flags/internal/flags"
)

// How many evaluation requests each SDK key makes in a day (ADR 0031).

func (s *Store) AddCounts(ctx context.Context, counts []flags.KeyCount) error {
	used := make([]mongo.WriteModel, 0, len(counts))
	added := make([]mongo.WriteModel, 0, len(counts))
	for _, n := range counts {
		key := n.KeyID.String()
		used = append(used, mongo.NewUpdateOneModel().SetFilter(bson.M{"_id": key}).
			SetUpdate(bson.M{"$max": bson.M{"lastUsedAt": n.LastUsedAt}}))
		added = append(added, mongo.NewUpdateOneModel().SetFilter(bson.M{"_id": n.Day.Format(time.DateOnly) + "/" + key}).
			SetUpdate(bson.M{
				"$inc":         bson.M{"single": n.Single, "bulk": n.Bulk, "unchanged": n.Unchanged, "refused": n.Refused},
				"$setOnInsert": bson.M{"day": n.Day, "keyId": key, "projectId": n.ProjectID.String()},
			}).SetUpsert(true))
	}
	// Counts go last: if either fails both are tried again, and only counts
	// would be wrong for being done twice.
	unordered := options.BulkWrite().SetOrdered(false)
	if _, err := s.keys.BulkWrite(ctx, used, unordered); err != nil {
		return fmt.Errorf("save when SDK keys were used: %w", err)
	}
	if _, err := s.counts.BulkWrite(ctx, added, unordered); err != nil {
		return fmt.Errorf("save evaluation counts: %w", err)
	}
	return nil
}

type countDoc struct {
	ID        string       `bson:"_id"` // an organisation's or a project's
	Single    int64        `bson:"single"`
	Bulk      int64        `bson:"bulk"`
	Unchanged int64        `bson:"unchanged"`
	Refused   int64        `bson:"refused"`
	Previous  int64        `bson:"previous"`
	Projects  []projectDoc `bson:"projects"`
}

func (s *Store) EvaluationCounts(ctx context.Context, byProject bool, from time.Time, days int) ([]flags.EvaluationCount, error) {
	now := bson.M{"$gte": bson.A{"$day", from}}
	sumIf := func(when, field any) bson.M { return bson.M{"$sum": bson.M{"$cond": bson.A{when, field, 0}}} }
	requests := bson.M{"$add": bson.A{"$single", "$bulk"}}
	sum := func(field string) bson.M { return bson.M{"$sum": "$" + field} }
	group := any("$_id")
	if !byProject {
		group = "$project.organisationId"
	}
	cur, err := s.counts.Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"day": bson.M{"$gte": from.AddDate(0, 0, -days), "$lt": from.AddDate(0, 0, days)}}}},
		{{Key: "$group", Value: bson.M{"_id": "$projectId", "single": sumIf(now, "$single"), "bulk": sumIf(now, "$bulk"),
			"unchanged": sumIf(now, "$unchanged"), "refused": sumIf(now, "$refused"), "previous": sumIf(bson.M{"$not": bson.A{now}}, requests)}}},
		{{Key: "$lookup", Value: bson.M{"from": s.projects.Name(), "localField": "_id", "foreignField": "_id", "as": "project"}}},
		{{Key: "$unwind", Value: "$project"}},
		{{Key: "$group", Value: bson.M{"_id": group, "single": sum("single"), "bulk": sum("bulk"), "unchanged": sum("unchanged"), "refused": sum("refused"),
			"previous": sum("previous"), "projects": bson.M{"$push": "$project"}}}},
		{{Key: "$set", Value: bson.M{"requests": requests}}},
		{{Key: "$match", Value: bson.M{"requests": bson.M{"$gt": 0}}}},
		{{Key: "$sort", Value: bson.D{{Key: "requests", Value: -1}, {Key: "_id", Value: 1}}}},
		{{Key: "$limit", Value: flags.MostCounted}},
	})
	if err != nil {
		return nil, err
	}
	var docs []countDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]flags.EvaluationCount, len(docs))
	of := map[string]int{} // which of out a project is part of
	projects := []string{}
	for i, d := range docs {
		out[i] = flags.EvaluationCount{Requests: flags.Requests{Single: d.Single, Bulk: d.Bulk, Unchanged: d.Unchanged, Refused: d.Refused}, Previous: d.Previous, Days: make([]int64, days)}
		for _, pd := range d.Projects {
			p, err := toProject(pd)
			if err != nil {
				return nil, err
			}
			out[i].OrganisationID = p.OrganisationID
			if byProject {
				out[i].Project = &p
			}
			of[pd.ID] = i
			projects = append(projects, pd.ID)
		}
	}
	return out, s.addDays(ctx, out, of, projects, from, days)
}

// addDays fills in each count's Days.
func (s *Store) addDays(ctx context.Context, out []flags.EvaluationCount, of map[string]int, projects []string, from time.Time, days int) error {
	cur, err := s.counts.Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"projectId": bson.M{"$in": projects}, "day": bson.M{"$gte": from, "$lt": from.AddDate(0, 0, days)}}}},
		{{Key: "$group", Value: bson.M{"_id": bson.M{"project": "$projectId", "day": "$day"}, "requests": bson.M{"$sum": bson.M{"$add": bson.A{"$single", "$bulk"}}}}}},
	})
	if err != nil {
		return err
	}
	var docs []struct {
		ID struct {
			Project string    `bson:"project"`
			Day     time.Time `bson:"day"`
		} `bson:"_id"`
		Requests int64 `bson:"requests"`
	}
	if err := cur.All(ctx, &docs); err != nil {
		return err
	}
	for _, d := range docs {
		out[of[d.ID.Project]].Days[int(d.ID.Day.Sub(from)/(24*time.Hour))] += d.Requests
	}
	return nil
}
