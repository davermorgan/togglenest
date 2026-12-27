// Package store keeps projects, flags and SDK keys in MongoDB (ADR 0003).
//
// Six collections:
//
//   - projects: one per project, with its environments.
//   - flags: one per flag, keyed by project and flag key. Variants are kept
//     as JSON text, so any value comes back exactly as it was sent, whole
//     numbers and all.
//   - sdkKeys: one per key, with the SHA-256 of its secret, never the secret.
//   - operatorActions: what operators did (ADR 0029).
//   - evaluationCounts: one per SDK key and day, with how many requests it
//     made (ADR 0031).
//   - limits: one per organisation that has limits of its own (ADR 0032).
package store

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/davermorgan/togglenest/services/flags/internal/flags"
)

// MaxFlags is the most flags evaluated at once for a project. Lists are
// paged, but evaluating them all for a browser SDK isn't.
const MaxFlags = 1000

// Store implements flags.Store.
type Store struct {
	projects *mongo.Collection
	flags    *mongo.Collection
	keys     *mongo.Collection
	actions  *mongo.Collection
	counts   *mongo.Collection
	limits   *mongo.Collection
	client   *mongo.Client
}

var _ flags.Store = (*Store)(nil)

// New uses database db on client. Call EnsureIndexes before serving.
func New(client *mongo.Client, db string) *Store {
	d := client.Database(db)
	return &Store{
		projects: d.Collection("projects"), flags: d.Collection("flags"), keys: d.Collection("sdkKeys"),
		actions: d.Collection("operatorActions"), counts: d.Collection("evaluationCounts"), limits: d.Collection("limits"), client: client,
	}
}

func (s *Store) Ping(ctx context.Context) error { return s.client.Ping(ctx, nil) }

// EnsureIndexes creates the indexes the queries need. It's safe to run on
// every start.
func (s *Store) EnsureIndexes(ctx context.Context) error {
	if _, err := s.projects.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "organisationId", Value: 1}, {Key: "_id", Value: 1}}, Options: options.Index().SetName("organisation"),
	}); err != nil {
		return fmt.Errorf("projects index: %w", err)
	}
	if _, err := s.flags.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "key", Value: 1}}, Options: options.Index().SetName("project_key").SetUnique(true),
	}); err != nil {
		return fmt.Errorf("flags index: %w", err)
	}
	if _, err := s.keys.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "hash", Value: 1}}, Options: options.Index().SetName("hash").SetUnique(true)},
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "_id", Value: 1}}, Options: options.Index().SetName("project")},
	}); err != nil {
		return fmt.Errorf("SDK keys indexes: %w", err)
	}
	if _, err := s.actions.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "at", Value: 1}}, Options: options.Index().SetName("expired").SetExpireAfterSeconds(int32(flags.ActionsKeptFor.Seconds())),
	}); err != nil {
		return fmt.Errorf("operator actions index: %w", err)
	}
	if _, err := s.counts.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "day", Value: 1}}, Options: options.Index().SetName("expired").SetExpireAfterSeconds(int32(flags.CountsKeptFor.Seconds()))},
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "day", Value: 1}}, Options: options.Index().SetName("project_day")},
	}); err != nil {
		return fmt.Errorf("evaluation counts indexes: %w", err)
	}
	return nil
}

type environmentDoc struct {
	Key  string `bson:"key"`
	Name string `bson:"name"`
}

type projectDoc struct {
	ID             string           `bson:"_id"`
	OrganisationID string           `bson:"organisationId"`
	Name           string           `bson:"name"`
	Environments   []environmentDoc `bson:"environments"`
	CreatedAt      time.Time        `bson:"createdAt"`
}

type settingDoc struct {
	Enabled bool       `bson:"enabled"`
	Variant string     `bson:"variant"`
	Rollout []shareDoc `bson:"rollout,omitempty"`
	// Rules are JSON, like variants, so condition values keep their JSON
	// types.
	Rules string `bson:"rules,omitempty"`
}

type shareDoc struct {
	Variant string `bson:"variant" json:"variant"`
	Weight  int    `bson:"weight" json:"weight"`
}

type ruleJSON struct {
	Name       string          `json:"name,omitempty"`
	Conditions []conditionJSON `json:"conditions"`
	Variant    string          `json:"variant,omitempty"`
	Rollout    []shareDoc      `json:"rollout,omitempty"`
}

type conditionJSON struct {
	Attribute string `json:"attribute"`
	Operator  string `json:"operator"`
	Values    []any  `json:"values"`
}

type flagDoc struct {
	ProjectID    string                `bson:"projectId"`
	Key          string                `bson:"key"`
	Name         string                `bson:"name"`
	Description  string                `bson:"description"`
	Type         string                `bson:"type"`
	Variants     string                `bson:"variants"` // JSON
	Environments map[string]settingDoc `bson:"environments"`
	Salt         string                `bson:"salt,omitempty"`
	Version      int                   `bson:"version"`
	CreatedAt    time.Time             `bson:"createdAt"`
	UpdatedAt    time.Time             `bson:"updatedAt"`
}

type keyDoc struct {
	ID          string     `bson:"_id"`
	ProjectID   string     `bson:"projectId"`
	Environment string     `bson:"environment"`
	Name        string     `bson:"name"`
	Hint        string     `bson:"hint"`
	Hash        string     `bson:"hash"`
	CreatedAt   time.Time  `bson:"createdAt"`
	LastUsedAt  *time.Time `bson:"lastUsedAt,omitempty"`
	// Set together, when an operator revokes it. Its hash is changed too, so
	// that nothing that looks keys up by their hash can miss it.
	RevokedAt     *time.Time `bson:"revokedAt,omitempty"`
	RevokedReason string     `bson:"revokedReason,omitempty"`
}

func (s *Store) CreateProject(ctx context.Context, p flags.Project) error {
	envs := make([]environmentDoc, len(p.Environments))
	for i, e := range p.Environments {
		envs[i] = environmentDoc(e)
	}
	_, err := s.projects.InsertOne(ctx, projectDoc{ID: p.ID.String(), OrganisationID: p.OrganisationID.String(), Name: p.Name, Environments: envs, CreatedAt: p.CreatedAt})
	return err
}

func (s *Store) Project(ctx context.Context, id uuid.UUID) (flags.Project, error) {
	var d projectDoc
	err := s.projects.FindOne(ctx, bson.M{"_id": id.String()}).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return flags.Project{}, flags.ErrNotFound
	}
	if err != nil {
		return flags.Project{}, err
	}
	return toProject(d)
}

func toProject(d projectDoc) (flags.Project, error) {
	id, err := uuid.Parse(d.ID)
	if err != nil {
		return flags.Project{}, fmt.Errorf("project ID %q: %w", d.ID, err)
	}
	org, err := uuid.Parse(d.OrganisationID)
	if err != nil {
		return flags.Project{}, fmt.Errorf("project %s's organisation ID: %w", d.ID, err)
	}
	p := flags.Project{ID: id, OrganisationID: org, Name: d.Name, CreatedAt: d.CreatedAt}
	for _, e := range d.Environments {
		p.Environments = append(p.Environments, flags.Environment(e))
	}
	return p, nil
}

// Projects pages by ID, which is a UUIDv7, so oldest first.
func (s *Store) Projects(ctx context.Context, organisationID uuid.UUID, limit int, cursor string) (flags.Page[flags.Project], error) {
	filter := bson.M{"organisationId": organisationID.String()}
	if cursor != "" {
		after, err := decodeCursor(cursor)
		if err != nil {
			return flags.Page[flags.Project]{}, err
		}
		filter["_id"] = bson.M{"$gt": after}
	}
	cur, err := s.projects.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}).SetLimit(int64(limit)+1))
	if err != nil {
		return flags.Page[flags.Project]{}, err
	}
	var docs []projectDoc
	if err := cur.All(ctx, &docs); err != nil {
		return flags.Page[flags.Project]{}, err
	}
	page := flags.Page[flags.Project]{Items: []flags.Project{}}
	for i, d := range docs {
		if i == limit {
			page.NextCursor = encodeCursor(docs[i-1].ID)
			break
		}
		p, err := toProject(d)
		if err != nil {
			return flags.Page[flags.Project]{}, err
		}
		page.Items = append(page.Items, p)
	}
	return page, nil
}

func flagID(projectID uuid.UUID, key string) bson.M {
	return bson.M{"projectId": projectID.String(), "key": key}
}

func toFlagDoc(f flags.Flag) (flagDoc, error) {
	variants, err := json.Marshal(f.Variants)
	if err != nil {
		return flagDoc{}, fmt.Errorf("flag %s's variants: %w", f.Key, err)
	}
	envs := make(map[string]settingDoc, len(f.Environments))
	for k, v := range f.Environments {
		d, err := toSettingDoc(v)
		if err != nil {
			return flagDoc{}, fmt.Errorf("flag %s's %s rules: %w", f.Key, k, err)
		}
		envs[k] = d
	}
	return flagDoc{
		ProjectID: f.ProjectID.String(), Key: f.Key, Name: f.Name, Description: f.Description, Type: string(f.Type),
		Variants: string(variants), Environments: envs, Salt: f.Salt, Version: f.Version, CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt,
	}, nil
}

func toFlag(d flagDoc) (flags.Flag, error) {
	project, err := uuid.Parse(d.ProjectID)
	if err != nil {
		return flags.Flag{}, fmt.Errorf("flag %s's project ID: %w", d.Key, err)
	}
	var variants map[string]any
	if err := json.Unmarshal([]byte(d.Variants), &variants); err != nil {
		return flags.Flag{}, fmt.Errorf("flag %s's variants: %w", d.Key, err)
	}
	envs := make(map[string]flags.Setting, len(d.Environments))
	for k, v := range d.Environments {
		set, err := toSetting(v)
		if err != nil {
			return flags.Flag{}, fmt.Errorf("flag %s's %s rules: %w", d.Key, k, err)
		}
		envs[k] = set
	}
	return flags.Flag{
		ProjectID: project, Key: d.Key, Name: d.Name, Description: d.Description, Type: flags.Type(d.Type),
		Variants: variants, Environments: envs, Salt: d.Salt, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}, nil
}

func toShareDocs(rollout []flags.Share) []shareDoc {
	if rollout == nil {
		return nil
	}
	out := make([]shareDoc, len(rollout))
	for i, sh := range rollout {
		out[i] = shareDoc(sh)
	}
	return out
}

func toShares(docs []shareDoc) []flags.Share {
	if docs == nil {
		return nil
	}
	out := make([]flags.Share, len(docs))
	for i, d := range docs {
		out[i] = flags.Share(d)
	}
	return out
}

func toSettingDoc(set flags.Setting) (settingDoc, error) {
	d := settingDoc{Enabled: set.Enabled, Variant: set.Variant, Rollout: toShareDocs(set.Rollout)}
	if len(set.Rules) == 0 {
		return d, nil
	}
	rules := make([]ruleJSON, len(set.Rules))
	for i, r := range set.Rules {
		conds := make([]conditionJSON, len(r.Conditions))
		for j, c := range r.Conditions {
			conds[j] = conditionJSON{Attribute: c.Attribute, Operator: string(c.Operator), Values: c.Values}
		}
		rules[i] = ruleJSON{Name: r.Name, Conditions: conds, Variant: r.Serve.Variant, Rollout: toShareDocs(r.Serve.Rollout)}
	}
	b, err := json.Marshal(rules)
	if err != nil {
		return settingDoc{}, err
	}
	d.Rules = string(b)
	return d, nil
}

func toSetting(d settingDoc) (flags.Setting, error) {
	set := flags.Setting{Enabled: d.Enabled, Variant: d.Variant, Rollout: toShares(d.Rollout)}
	if d.Rules == "" {
		return set, nil
	}
	var rules []ruleJSON
	if err := json.Unmarshal([]byte(d.Rules), &rules); err != nil {
		return flags.Setting{}, err
	}
	set.Rules = make([]flags.Rule, len(rules))
	for i, r := range rules {
		conds := make([]flags.Condition, len(r.Conditions))
		for j, c := range r.Conditions {
			conds[j] = flags.Condition{Attribute: c.Attribute, Operator: flags.Operator(c.Operator), Values: c.Values}
		}
		set.Rules[i] = flags.Rule{Name: r.Name, Conditions: conds, Serve: flags.Serve{Variant: r.Variant, Rollout: toShares(r.Rollout)}}
	}
	return set, nil
}

func (s *Store) CreateFlag(ctx context.Context, f flags.Flag) error {
	d, err := toFlagDoc(f)
	if err != nil {
		return err
	}
	_, err = s.flags.InsertOne(ctx, d)
	if mongo.IsDuplicateKeyError(err) {
		return flags.ErrFlagExists
	}
	return err
}

func (s *Store) Flag(ctx context.Context, projectID uuid.UUID, key string) (flags.Flag, error) {
	var d flagDoc
	err := s.flags.FindOne(ctx, flagID(projectID, key)).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return flags.Flag{}, flags.ErrNotFound
	}
	if err != nil {
		return flags.Flag{}, err
	}
	return toFlag(d)
}

func (s *Store) Flags(ctx context.Context, projectID uuid.UUID, limit int, cursor string) (flags.Page[flags.Flag], error) {
	filter := bson.M{"projectId": projectID.String()}
	if cursor != "" {
		after, err := decodeCursor(cursor)
		if err != nil {
			return flags.Page[flags.Flag]{}, err
		}
		filter["key"] = bson.M{"$gt": after}
	}
	fs, err := s.findFlags(ctx, filter, limit+1)
	if err != nil {
		return flags.Page[flags.Flag]{}, err
	}
	page := flags.Page[flags.Flag]{Items: fs}
	if len(fs) > limit {
		page.Items = fs[:limit]
		page.NextCursor = encodeCursor(fs[limit-1].Key)
	}
	return page, nil
}

func (s *Store) AllFlags(ctx context.Context, projectID uuid.UUID) ([]flags.Flag, error) {
	return s.findFlags(ctx, bson.M{"projectId": projectID.String()}, MaxFlags)
}

func (s *Store) findFlags(ctx context.Context, filter bson.M, limit int) ([]flags.Flag, error) {
	cur, err := s.flags.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "key", Value: 1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	var docs []flagDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]flags.Flag, 0, len(docs))
	for _, d := range docs {
		f, err := toFlag(d)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

func (s *Store) UpdateFlag(ctx context.Context, f flags.Flag, basedOn int) error {
	d, err := toFlagDoc(f)
	if err != nil {
		return err
	}
	filter := flagID(f.ProjectID, f.Key)
	filter["version"] = basedOn
	res, err := s.flags.ReplaceOne(ctx, filter, d)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		// Gone, or changed by someone else in the meantime.
		if _, err := s.Flag(ctx, f.ProjectID, f.Key); err != nil {
			return err
		}
		return flags.ErrVersionConflict
	}
	return nil
}

func (s *Store) DeleteFlag(ctx context.Context, projectID uuid.UUID, key string) error {
	res, err := s.flags.DeleteOne(ctx, flagID(projectID, key))
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return flags.ErrNotFound
	}
	return nil
}

func (s *Store) CreateSDKKey(ctx context.Context, k flags.SDKKey) error {
	_, err := s.keys.InsertOne(ctx, keyDoc{
		ID: k.ID.String(), ProjectID: k.ProjectID.String(), Environment: k.Environment,
		Name: k.Name, Hint: k.Hint, Hash: k.Hash, CreatedAt: k.CreatedAt,
	})
	return err
}

func toKey(d keyDoc) (flags.SDKKey, error) {
	id, err := uuid.Parse(d.ID)
	if err != nil {
		return flags.SDKKey{}, fmt.Errorf("SDK key ID %q: %w", d.ID, err)
	}
	project, err := uuid.Parse(d.ProjectID)
	if err != nil {
		return flags.SDKKey{}, fmt.Errorf("SDK key %s's project ID: %w", d.ID, err)
	}
	k := flags.SDKKey{ID: id, ProjectID: project, Environment: d.Environment, Name: d.Name, Hint: d.Hint, Hash: d.Hash, CreatedAt: d.CreatedAt, LastUsedAt: d.LastUsedAt}
	if d.RevokedAt != nil {
		k.Revoked = &flags.Revocation{At: *d.RevokedAt, Reason: d.RevokedReason}
	}
	return k, nil
}

func (s *Store) SDKKeys(ctx context.Context, projectID uuid.UUID) ([]flags.SDKKey, error) {
	cur, err := s.keys.Find(ctx, bson.M{"projectId": projectID.String()}, options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}))
	if err != nil {
		return nil, err
	}
	var docs []keyDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]flags.SDKKey, 0, len(docs))
	for _, d := range docs {
		k, err := toKey(d)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, nil
}

func (s *Store) SDKKeyByHash(ctx context.Context, hash string) (flags.SDKKey, error) {
	return s.oneKey(ctx, bson.M{"hash": hash})
}

func (s *Store) oneKey(ctx context.Context, filter bson.M) (flags.SDKKey, error) {
	var d keyDoc
	err := s.keys.FindOne(ctx, filter).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return flags.SDKKey{}, flags.ErrNotFound
	}
	if err != nil {
		return flags.SDKKey{}, err
	}
	return toKey(d)
}

func (s *Store) Usage(ctx context.Context, organisationIDs []uuid.UUID) (flags.Usage, error) {
	ids := make([]string, len(organisationIDs))
	for i, id := range organisationIDs {
		ids[i] = id.String()
	}
	cur, err := s.projects.Find(ctx, bson.M{"organisationId": bson.M{"$in": ids}}, options.Find().SetProjection(bson.M{"organisationId": 1}))
	if err != nil {
		return flags.Usage{}, err
	}
	var projects []projectDoc
	if err := cur.All(ctx, &projects); err != nil {
		return flags.Usage{}, err
	}
	if len(projects) == 0 {
		return flags.Usage{}, nil
	}
	projectIDs := make([]string, len(projects))
	organisationOf := make(map[string]string, len(projects))
	withProject, withKey, evaluating := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i, p := range projects {
		projectIDs[i], organisationOf[p.ID] = p.ID, p.OrganisationID
		withProject[p.OrganisationID] = true
	}
	var keyed []string
	if err := s.keys.Distinct(ctx, "projectId", bson.M{"projectId": bson.M{"$in": projectIDs}}).Decode(&keyed); err != nil {
		return flags.Usage{}, err
	}
	for _, id := range keyed {
		withKey[organisationOf[id]] = true
	}
	// From the counts, as a key that was used may be gone.
	var counted []string
	if err := s.counts.Distinct(ctx, "projectId", bson.M{"projectId": bson.M{"$in": projectIDs}}).Decode(&counted); err != nil {
		return flags.Usage{}, err
	}
	for _, id := range counted {
		evaluating[organisationOf[id]] = true
	}
	return flags.Usage{WithProject: len(withProject), WithSDKKey: len(withKey), Evaluating: len(evaluating)}, nil
}

func (s *Store) DeleteSDKKey(ctx context.Context, projectID, id uuid.UUID) error {
	res, err := s.keys.DeleteOne(ctx, bson.M{"_id": id.String(), "projectId": projectID.String()})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return flags.ErrNotFound
	}
	return nil
}

// A cursor is the last item's sort key, so the next page starts after it.
func encodeCursor(after string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(after))
}

func decodeCursor(c string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil || len(raw) == 0 {
		return "", flags.ErrInvalidCursor
	}
	return string(raw), nil
}
