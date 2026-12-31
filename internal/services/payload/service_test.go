package payload_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"user-base/internal/models"
	"user-base/internal/services/payload"
	"user-base/internal/storage/repositories"
	dataModelRepo "user-base/internal/storage/repositories/data_model"
	payloadRepo "user-base/internal/storage/repositories/payload"
)

type fakeTx struct{}

func (f *fakeTx) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type fakeDMStore struct {
	dms map[string]*models.DataModel
}

func (s *fakeDMStore) Create(context.Context, *models.DataModel) error { return nil }
func (s *fakeDMStore) FindByID(_ context.Context, id string) (*models.DataModel, error) {
	dm, ok := s.dms[id]
	if !ok {
		return nil, models.ErrNotFound
	}
	cp := *dm
	return &cp, nil
}
func (s *fakeDMStore) ListByOwner(context.Context, string, bool, int, int) ([]*models.DataModel, int, error) {
	return nil, 0, nil
}
func (s *fakeDMStore) Save(context.Context, dataModelRepo.SaveDataModelDTO) (*models.DataModel, error) {
	return nil, nil
}
func (s *fakeDMStore) FindByFilter(context.Context, dataModelRepo.DataModelFilter) (*repositories.PaginationDTO[*models.DataModel], error) {
	return &repositories.PaginationDTO[*models.DataModel]{}, nil
}
func (s *fakeDMStore) Update(context.Context, dataModelRepo.SaveDataModelDTO) error { return nil }
func (s *fakeDMStore) UpdateModel(context.Context, *models.DataModel) error         { return nil }
func (s *fakeDMStore) Delete(context.Context, string) error                         { return nil }
func (s *fakeDMStore) UpdatePayloadConfig(context.Context, string, models.PayloadConfiguration, time.Time) error {
	return nil
}
func (s *fakeDMStore) UpdateOwner(context.Context, string, string, time.Time) error { return nil }
func (s *fakeDMStore) UpdateStatus(context.Context, string, models.LifecycleStatus, *time.Time, time.Time) error {
	return nil
}
func (s *fakeDMStore) CreateTransfer(context.Context, *models.OwnershipTransfer) error { return nil }
func (s *fakeDMStore) FindTransferByID(context.Context, string) (*models.OwnershipTransfer, error) {
	return nil, models.ErrNotFound
}
func (s *fakeDMStore) FindPendingTransferByDataModel(context.Context, string) (*models.OwnershipTransfer, error) {
	return nil, models.ErrNotFound
}
func (s *fakeDMStore) ListTransfersForMerchant(context.Context, string, int, int) ([]*models.OwnershipTransfer, int, error) {
	return nil, 0, nil
}
func (s *fakeDMStore) UpdateTransferStatus(context.Context, string, models.OwnershipTransferStatus, *time.Time, time.Time) error {
	return nil
}
func (s *fakeDMStore) CreateOwnershipHistory(context.Context, *models.OwnershipHistory) error {
	return nil
}
func (s *fakeDMStore) CloseActiveOwnershipHistory(context.Context, string, time.Time) error {
	return nil
}
func (s *fakeDMStore) ListOwnershipHistory(context.Context, string) ([]*models.OwnershipHistory, error) {
	return nil, nil
}
func (s *fakeDMStore) CreateChallenge(context.Context, *models.ConfirmationChallenge) error {
	return nil
}
func (s *fakeDMStore) FindChallengeByTokenHash(context.Context, string) (*models.ConfirmationChallenge, error) {
	return nil, models.ErrNotFound
}
func (s *fakeDMStore) MarkChallengeConsumed(context.Context, string, time.Time) error { return nil }
func (s *fakeDMStore) CreateAuditEvent(context.Context, *models.AuditEvent) error     { return nil }

type memPayloadStore struct {
	payloads map[string]*models.Payload
	fields   map[string]*models.Field
	mandates map[string]*models.TransitionMandate
}

func newMemPayloadStore() *memPayloadStore {
	return &memPayloadStore{
		payloads: make(map[string]*models.Payload),
		fields:   make(map[string]*models.Field),
		mandates: make(map[string]*models.TransitionMandate),
	}
}

func (s *memPayloadStore) Save(context.Context, payloadRepo.SavePayloadDTO) (*models.Payload, error) {
	return nil, nil
}
func (s *memPayloadStore) FindByID(ctx context.Context, id string) (*models.Payload, error) {
	return s.FindPayloadByID(ctx, id)
}
func (s *memPayloadStore) FindByFilter(context.Context, payloadRepo.PayloadFilter) (*repositories.PaginationDTO[*models.Payload], error) {
	return &repositories.PaginationDTO[*models.Payload]{}, nil
}
func (s *memPayloadStore) Update(context.Context, payloadRepo.SavePayloadDTO) error { return nil }
func (s *memPayloadStore) Delete(context.Context, string) error                     { return nil }
func (s *memPayloadStore) CreatePayload(_ context.Context, p *models.Payload) error {
	cp := *p
	s.payloads[p.ID] = &cp
	return nil
}
func (s *memPayloadStore) FindPayloadByID(_ context.Context, id string) (*models.Payload, error) {
	p, ok := s.payloads[id]
	if !ok {
		return nil, models.ErrNotFound
	}
	cp := *p
	cp.Fields = nil
	for _, f := range s.fields {
		if f.PayloadID == p.ID && f.Status == models.StatusActive {
			cp.Fields = append(cp.Fields, *f)
		}
	}
	cp.TransitionMandates = nil
	for _, m := range s.mandates {
		if m.PayloadID == p.ID {
			cp.TransitionMandates = append(cp.TransitionMandates, *m)
		}
	}
	return &cp, nil
}
func (s *memPayloadStore) ListPayloadsByDataModel(_ context.Context, dmID string, includeDeleted bool) ([]*models.Payload, error) {
	var out []*models.Payload
	for _, p := range s.payloads {
		if p.DataModelID == dmID && (includeDeleted || p.Status == models.StatusActive) {
			hydrated, _ := s.FindPayloadByID(context.Background(), p.ID)
			out = append(out, hydrated)
		}
	}
	return out, nil
}
func (s *memPayloadStore) UpdatePayload(_ context.Context, p *models.Payload) error {
	s.payloads[p.ID].Name = p.Name
	s.payloads[p.ID].Description = p.Description
	s.payloads[p.ID].UpdatedAt = p.UpdatedAt
	return nil
}
func (s *memPayloadStore) VersionPayload(_ context.Context, id string, ver int, frozenAt, updatedAt time.Time) error {
	p := s.payloads[id]
	p.Versioned = true
	p.Version = &ver
	p.FrozenAt = &frozenAt
	p.UpdatedAt = updatedAt
	return nil
}
func (s *memPayloadStore) NextPayloadVersion(_ context.Context, dmID string) (int, error) {
	max := 0
	for _, p := range s.payloads {
		if p.DataModelID == dmID && p.Version != nil && *p.Version > max {
			max = *p.Version
		}
	}
	return max + 1, nil
}
func (s *memPayloadStore) SoftDeletePayload(_ context.Context, id string, delAt, updAt time.Time) error {
	p := s.payloads[id]
	p.Status = models.StatusDeleted
	p.DeletedAt = &delAt
	p.UpdatedAt = updAt
	return nil
}
func (s *memPayloadStore) UpdatePayloadsStatusByDataModel(context.Context, string, models.LifecycleStatus, models.LifecycleStatus, *time.Time, time.Time) error {
	return nil
}
func (s *memPayloadStore) CreateField(_ context.Context, f *models.Field) error {
	cp := *f
	s.fields[f.ID] = &cp
	return nil
}
func (s *memPayloadStore) FindFieldByID(_ context.Context, id string) (*models.Field, error) {
	f, ok := s.fields[id]
	if !ok {
		return nil, models.ErrNotFound
	}
	cp := *f
	return &cp, nil
}
func (s *memPayloadStore) ListFieldsByPayload(context.Context, string) ([]*models.Field, error) {
	return nil, nil
}
func (s *memPayloadStore) UpdateField(_ context.Context, f *models.Field) error {
	cp := *f
	s.fields[f.ID] = &cp
	return nil
}
func (s *memPayloadStore) ReorderFields(context.Context, string, map[string]int, time.Time) error {
	return nil
}
func (s *memPayloadStore) SoftDeleteField(_ context.Context, id string, updAt time.Time) error {
	s.fields[id].Status = models.StatusDeleted
	s.fields[id].UpdatedAt = updAt
	return nil
}
func (s *memPayloadStore) CreateTransitionMandate(_ context.Context, m *models.TransitionMandate) error {
	cp := *m
	s.mandates[m.ID] = &cp
	return nil
}
func (s *memPayloadStore) FindTransitionMandateByID(_ context.Context, id string) (*models.TransitionMandate, error) {
	m, ok := s.mandates[id]
	if !ok {
		return nil, models.ErrNotFound
	}
	cp := *m
	return &cp, nil
}
func (s *memPayloadStore) ListTransitionMandatesByPayload(context.Context, string) ([]*models.TransitionMandate, error) {
	return nil, nil
}
func (s *memPayloadStore) UpdateTransitionMandate(_ context.Context, m *models.TransitionMandate) error {
	cp := *m
	s.mandates[m.ID] = &cp
	return nil
}
func (s *memPayloadStore) DeleteTransitionMandate(_ context.Context, id string) error {
	delete(s.mandates, id)
	return nil
}

func TestPayloadVersioningCloningAndMandates(t *testing.T) {
	ctx := context.Background()
	dmStore := &fakeDMStore{
		dms: map[string]*models.DataModel{
			"dm_1": {ID: "dm_1", OwnerID: "m1", Status: models.StatusActive},
		},
	}
	plStore := newMemPayloadStore()
	svc := payload.NewService(plStore, dmStore, &fakeTx{})

	p1, err := svc.CreatePayload(ctx, "m1", payload.CreatePayloadRequest{DataModelID: "dm_1", Name: "V1"})
	if err != nil {
		t.Fatalf("CreatePayload failed: %v", err)
	}
	f1, err := svc.AddField(ctx, "m1", payload.FieldInputRequest{PayloadID: p1.ID, Name: "email", FieldType: models.FieldTypeShortText, Required: true})
	if err != nil {
		t.Fatalf("AddField failed: %v", err)
	}
	if _, err := svc.AddTransitionMandate(ctx, "m1", payload.TransitionMandateRequest{
		PayloadID: p1.ID, TargetFieldID: f1.ID, Required: true, DefaultValue: "default@test.com",
	}); err != nil {
		t.Fatalf("AddTransitionMandate failed: %v", err)
	}
	// Mandate referencing non-existent field in target Payload fails
	if _, err := svc.AddTransitionMandate(ctx, "m1", payload.TransitionMandateRequest{
		PayloadID: p1.ID, TargetFieldID: "other_payload_field",
	}); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation for foreign field mandate, got %v", err)
	}

	// Version p1 (idempotent)
	v1, err := svc.VersionPayload(ctx, "m1", p1.ID)
	if err != nil || !v1.Versioned || *v1.Version != 1 {
		t.Fatalf("expected v1 versioned=true version=1, got %+v err=%v", v1, err)
	}
	v1Again, err := svc.VersionPayload(ctx, "m1", p1.ID)
	if err != nil || *v1Again.Version != 1 {
		t.Fatalf("expected idempotent version=1, got %+v err=%v", v1Again, err)
	}

	// Versioned payload is immutable and cannot be deleted
	if _, err := svc.AddField(ctx, "m1", payload.FieldInputRequest{PayloadID: p1.ID, Name: "extra", FieldType: models.FieldTypeShortText}); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("expected ErrConflict editing versioned payload, got %v", err)
	}
	if err := svc.SoftDeletePayload(ctx, "m1", p1.ID); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("expected ErrConflict deleting versioned payload, got %v", err)
	}

	// Clone v1 -> unversioned p2 preserving StableID and mandates
	p2, err := svc.ClonePayload(ctx, "m1", payload.ClonePayloadRequest{SourcePayloadID: p1.ID, Name: "V2"})
	if err != nil {
		t.Fatalf("ClonePayload failed: %v", err)
	}
	if p2.Versioned || p2.SourcePayloadID == nil || *p2.SourcePayloadID != p1.ID {
		t.Fatalf("expected unversioned clone with source_payload_id=%s, got %+v", p1.ID, p2)
	}
	if len(p2.Fields) != 1 || p2.Fields[0].EffectiveStableID() != f1.EffectiveStableID() || len(p2.TransitionMandates) != 1 {
		t.Fatalf("expected preserved StableID and copied mandate, got fields=%+v mandates=%+v", p2.Fields, p2.TransitionMandates)
	}
}
