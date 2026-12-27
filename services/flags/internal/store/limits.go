package store

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/davermorgan/togglenest/services/flags/internal/flags"
)

// Organisations' own limits (ADR 0032).

type limitsDoc struct {
	Projects          int `bson:"projects,omitempty"`
	Flags             int `bson:"flags,omitempty"`
	SDKKeys           int `bson:"sdkKeys,omitempty"`
	RequestsPerSecond int `bson:"requestsPerSecond,omitempty"`
}

func (s *Store) Limits(ctx context.Context, organisationID uuid.UUID) (flags.Limits, error) {
	return s.limitsOf(ctx, organisationID.String())
}

func (s *Store) limitsOf(ctx context.Context, organisationID string) (flags.Limits, error) {
	var d limitsDoc
	err := s.limits.FindOne(ctx, bson.M{"_id": organisationID}).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return flags.Limits{}, nil
	}
	return flags.Limits(d), err
}

func (s *Store) ProjectLimits(ctx context.Context, projectID uuid.UUID) (flags.Limits, error) {
	var p projectDoc
	err := s.projects.FindOne(ctx, bson.M{"_id": projectID.String()}, options.FindOne().SetProjection(bson.M{"organisationId": 1})).Decode(&p)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return flags.Limits{}, flags.ErrNotFound
	}
	if err != nil {
		return flags.Limits{}, err
	}
	return s.limitsOf(ctx, p.OrganisationID)
}

func (s *Store) SetLimits(ctx context.Context, organisationID uuid.UUID, own flags.Limits, a flags.Action) error {
	id := bson.M{"_id": organisationID.String()}
	return s.inTransaction(ctx, func(ctx context.Context) error {
		var err error
		if own == (flags.Limits{}) {
			_, err = s.limits.DeleteOne(ctx, id)
		} else {
			_, err = s.limits.ReplaceOne(ctx, id, limitsDoc(own), options.Replace().SetUpsert(true))
		}
		if err != nil {
			return err
		}
		return s.record(ctx, a)
	})
}

func (s *Store) CountProjects(ctx context.Context, organisationID uuid.UUID) (int, error) {
	n, err := s.projects.CountDocuments(ctx, bson.M{"organisationId": organisationID.String()})
	return int(n), err
}

func (s *Store) CountFlags(ctx context.Context, projectID uuid.UUID) (int, error) {
	n, err := s.flags.CountDocuments(ctx, bson.M{"projectId": projectID.String()})
	return int(n), err
}

func (s *Store) CountSDKKeys(ctx context.Context, projectID uuid.UUID) (int, error) {
	n, err := s.keys.CountDocuments(ctx, bson.M{"projectId": projectID.String(), "revokedAt": nil})
	return int(n), err
}
