package datamodel_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"user-base/internal/models"
	"user-base/internal/services/datamodel"
	"user-base/internal/storage/repositories"
	dataModelRepo "user-base/internal/storage/repositories/data_model"
	merchantRepo "user-base/internal/storage/repositories/merchant"
	payloadRepo "user-base/internal/storage/repositories/payload"
	dataInstanceRepo "user-base/internal/storage/repositories/data_instance"
)

type fakeTx struct{}

func (f *fakeTx) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type fakeMerchantStore struct {
	merchants map[string]*models.Merchant
}

func (s *fakeMerchantStore) Save(context.Context, merchantRepo.SaveMerchantDTO) (*models.Merchant, error) {
	return nil, nil
}
func (s *fakeMerchantStore) FindByID(ctx context.Context, id string) (*models.Merchant, error) {
	return s.FindMerchantByID(ctx, id)
}
func (s *fakeMerchantStore) FindByFilter(context.Context, merchantRepo.MerchantFilter) (*repositories.PaginationDTO[*models.Merchant], error) {
	return &repositories.PaginationDTO[*models.Merchant]{}, nil
}
func (s *fakeMerchantStore) Update(context.Context, merchantRepo.SaveMerchantDTO) error { return nil }
func (s *fakeMerchantStore) Delete(context.Context, string) error                       { return nil }
func (s *fakeMerchantStore) CreateMerchant(context.Context, *models.Merchant) error     { return nil }
func (s *fakeMerchantStore) FindMerchantByID(_ context.Context, id string) (*models.Merchant, error) {
	m, ok := s.merchants[id]
	if !ok {
		return nil, models.ErrNotFound
	}
	return m, nil
}
func (s *fakeMerchantStore) FindMerchantByEmail(context.Context, string) (*models.Merchant, error) {
	return nil, models.ErrNotFound
}
func (s *fakeMerchantStore) UpdateMerchantStatus(context.Context, string, models.MerchantStatus, time.Time) error {
	return nil
}
func (s *fakeMerchantStore) UpsertTOTPCredential(context.Context, *models.MerchantTOTPCredential) error {
	return nil
}
func (s *fakeMerchantStore) FindTOTPCredential(context.Context, string) (*models.MerchantTOTPCredential, error) {
	return nil, models.ErrNotFound
}
func (s *fakeMerchantStore) ReplaceRecoveryCodes(context.Context, string, []*models.MerchantRecoveryCode) error {
	return nil
}
func (s *fakeMerchantStore) FindUnusedRecoveryCode(context.Context, string, string) (*models.MerchantRecoveryCode, error) {
	return nil, models.ErrNotFound
}
func (s *fakeMerchantStore) MarkRecoveryCodeUsed(context.Context, string, time.Time) error {
	return nil
}
func (s *fakeMerchantStore) CreateAuthToken(context.Context, *models.AuthToken) error { return nil }
func (s *fakeMerchantStore) FindAuthTokenByHash(context.Context, string) (*models.AuthToken, error) {
	return nil, models.ErrNotFound
}
func (s *fakeMerchantStore) ListAuthTokensByMerchant(context.Context, string) ([]*models.AuthToken, error) {
	return nil, nil
}
func (s *fakeMerchantStore) RevokeAuthToken(context.Context, string, string, time.Time) error {
	return nil
}
func (s *fakeMerchantStore) RevokeAllAuthTokens(context.Context, string, time.Time) error {
	return nil
}

type fakeDMStore struct {
	dms        map[string]*models.DataModel
	transfers  map[string]*models.OwnershipTransfer
	history    []*models.OwnershipHistory
	challenges map[string]*models.ConfirmationChallenge
	audits     []*models.AuditEvent
}

func newFakeDMStore() *fakeDMStore {
	return &fakeDMStore{
		dms:        make(map[string]*models.DataModel),
		transfers:  make(map[string]*models.OwnershipTransfer),
		challenges: make(map[string]*models.ConfirmationChallenge),
	}
}

func (s *fakeDMStore) Create(_ context.Context, dm *models.DataModel) error {
	cp := *dm
	s.dms[dm.ID] = &cp
	return nil
}
func (s *fakeDMStore) FindByID(_ context.Context, id string) (*models.DataModel, error) {
	dm, ok := s.dms[id]
	if !ok {
		return nil, models.ErrNotFound
	}
	cp := *dm
	return &cp, nil
}
func (s *fakeDMStore) ListByOwner(_ context.Context, ownerID string, includeDeleted bool, limit, offset int) ([]*models.DataModel, int, error) {
	var all []*models.DataModel
	for _, dm := range s.dms {
		if dm.OwnerID == ownerID && (includeDeleted || dm.Status == models.StatusActive) {
			cp := *dm
			all = append(all, &cp)
		}
	}
	total := len(all)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return all[offset:end], total, nil
}
func (s *fakeDMStore) Save(context.Context, dataModelRepo.SaveDataModelDTO) (*models.DataModel, error) {
	return nil, nil
}
func (s *fakeDMStore) FindByFilter(context.Context, dataModelRepo.DataModelFilter) (*repositories.PaginationDTO[*models.DataModel], error) {
	return &repositories.PaginationDTO[*models.DataModel]{}, nil
}
func (s *fakeDMStore) Update(context.Context, dataModelRepo.SaveDataModelDTO) error { return nil }
func (s *fakeDMStore) Delete(context.Context, string) error                         { return nil }
func (s *fakeDMStore) UpdateModel(_ context.Context, dm *models.DataModel) error {
	cp := *dm
	s.dms[dm.ID] = &cp
	return nil
}
func (s *fakeDMStore) UpdatePayloadConfig(_ context.Context, id string, cfg models.PayloadConfiguration, updatedAt time.Time) error {
	dm, ok := s.dms[id]
	if !ok {
		return models.ErrNotFound
	}
	dm.PayloadConfig = cfg
	dm.UpdatedAt = updatedAt
	return nil
}
func (s *fakeDMStore) UpdateOwner(_ context.Context, id, newOwnerID string, updatedAt time.Time) error {
	dm, ok := s.dms[id]
	if !ok {
		return models.ErrNotFound
	}
	dm.OwnerID = newOwnerID
	dm.UpdatedAt = updatedAt
	return nil
}
func (s *fakeDMStore) UpdateStatus(_ context.Context, id string, status models.LifecycleStatus, deletedAt *time.Time, updatedAt time.Time) error {
	dm, ok := s.dms[id]
	if !ok {
		return models.ErrNotFound
	}
	dm.Status = status
	dm.DeletedAt = deletedAt
	dm.UpdatedAt = updatedAt
	return nil
}
func (s *fakeDMStore) CreateTransfer(_ context.Context, tr *models.OwnershipTransfer) error {
	cp := *tr
	s.transfers[tr.ID] = &cp
	return nil
}
func (s *fakeDMStore) FindTransferByID(_ context.Context, id string) (*models.OwnershipTransfer, error) {
	tr, ok := s.transfers[id]
	if !ok {
		return nil, models.ErrNotFound
	}
	cp := *tr
	return &cp, nil
}
func (s *fakeDMStore) FindPendingTransferByDataModel(_ context.Context, dataModelID string) (*models.OwnershipTransfer, error) {
	for _, tr := range s.transfers {
		if tr.DataModelID == dataModelID && tr.Status == models.TransferPending {
			cp := *tr
			return &cp, nil
		}
	}
	return nil, models.ErrNotFound
}
func (s *fakeDMStore) ListTransfersForMerchant(_ context.Context, merchantID string, limit, offset int) ([]*models.OwnershipTransfer, int, error) {
	var all []*models.OwnershipTransfer
	for _, tr := range s.transfers {
		if tr.FromOwnerID == merchantID || tr.ToOwnerID == merchantID {
			cp := *tr
			all = append(all, &cp)
		}
	}
	return all, len(all), nil
}
func (s *fakeDMStore) UpdateTransferStatus(_ context.Context, id string, status models.OwnershipTransferStatus, resolvedAt *time.Time, updatedAt time.Time) error {
	tr, ok := s.transfers[id]
	if !ok {
		return models.ErrNotFound
	}
	tr.Status = status
	tr.ResolvedAt = resolvedAt
	tr.UpdatedAt = updatedAt
	return nil
}
func (s *fakeDMStore) CreateOwnershipHistory(_ context.Context, h *models.OwnershipHistory) error {
	cp := *h
	s.history = append(s.history, &cp)
	return nil
}
func (s *fakeDMStore) CloseActiveOwnershipHistory(_ context.Context, dataModelID string, endedAt time.Time) error {
	for _, h := range s.history {
		if h.DataModelID == dataModelID && h.EndedAt == nil {
			h.EndedAt = &endedAt
		}
	}
	return nil
}
func (s *fakeDMStore) ListOwnershipHistory(_ context.Context, dataModelID string) ([]*models.OwnershipHistory, error) {
	var out []*models.OwnershipHistory
	for _, h := range s.history {
		if h.DataModelID == dataModelID {
			cp := *h
			out = append(out, &cp)
		}
	}
	return out, nil
}
func (s *fakeDMStore) CreateChallenge(_ context.Context, ch *models.ConfirmationChallenge) error {
	cp := *ch
	s.challenges[ch.TokenHash] = &cp
	return nil
}
func (s *fakeDMStore) FindChallengeByTokenHash(_ context.Context, tokenHash string) (*models.ConfirmationChallenge, error) {
	ch, ok := s.challenges[tokenHash]
	if !ok {
		return nil, models.ErrNotFound
	}
	cp := *ch
	return &cp, nil
}
func (s *fakeDMStore) MarkChallengeConsumed(_ context.Context, id string, consumedAt time.Time) error {
	for _, ch := range s.challenges {
		if ch.ID == id {
			ch.ConsumedAt = &consumedAt
			return nil
		}
	}
	return models.ErrNotFound
}
func (s *fakeDMStore) CreateAuditEvent(_ context.Context, ev *models.AuditEvent) error {
	s.audits = append(s.audits, ev)
	return nil
}

type fakePayloadCascade struct {
	statuses map[string]models.LifecycleStatus
}

func (s *fakePayloadCascade) Save(context.Context, payloadRepo.SavePayloadDTO) (*models.Payload, error) {
	return nil, nil
}
func (s *fakePayloadCascade) FindByID(ctx context.Context, id string) (*models.Payload, error) {
	return s.FindPayloadByID(ctx, id)
}
func (s *fakePayloadCascade) FindByFilter(context.Context, payloadRepo.PayloadFilter) (*repositories.PaginationDTO[*models.Payload], error) {
	return &repositories.PaginationDTO[*models.Payload]{}, nil
}
func (s *fakePayloadCascade) Update(context.Context, payloadRepo.SavePayloadDTO) error { return nil }
func (s *fakePayloadCascade) Delete(context.Context, string) error                     { return nil }
func (s *fakePayloadCascade) CreatePayload(context.Context, *models.Payload) error     { return nil }
func (s *fakePayloadCascade) FindPayloadByID(context.Context, string) (*models.Payload, error) {
	return nil, models.ErrNotFound
}
func (s *fakePayloadCascade) ListPayloadsByDataModel(context.Context, string, bool) ([]*models.Payload, error) {
	return nil, nil
}
func (s *fakePayloadCascade) UpdatePayload(context.Context, *models.Payload) error { return nil }
func (s *fakePayloadCascade) VersionPayload(context.Context, string, int, time.Time, time.Time) error {
	return nil
}
func (s *fakePayloadCascade) NextPayloadVersion(context.Context, string) (int, error) { return 1, nil }
func (s *fakePayloadCascade) SoftDeletePayload(context.Context, string, time.Time, time.Time) error {
	return nil
}
func (s *fakePayloadCascade) UpdatePayloadsStatusByDataModel(_ context.Context, dmID string, _, toStatus models.LifecycleStatus, _ *time.Time, _ time.Time) error {
	s.statuses[dmID] = toStatus
	return nil
}
func (s *fakePayloadCascade) CreateField(context.Context, *models.Field) error { return nil }
func (s *fakePayloadCascade) FindFieldByID(context.Context, string) (*models.Field, error) {
	return nil, models.ErrNotFound
}
func (s *fakePayloadCascade) ListFieldsByPayload(context.Context, string) ([]*models.Field, error) {
	return nil, nil
}
func (s *fakePayloadCascade) UpdateField(context.Context, *models.Field) error { return nil }
func (s *fakePayloadCascade) ReorderFields(context.Context, string, map[string]int, time.Time) error {
	return nil
}
func (s *fakePayloadCascade) SoftDeleteField(context.Context, string, time.Time) error { return nil }
func (s *fakePayloadCascade) CreateTransitionMandate(context.Context, *models.TransitionMandate) error {
	return nil
}
func (s *fakePayloadCascade) FindTransitionMandateByID(context.Context, string) (*models.TransitionMandate, error) {
	return nil, models.ErrNotFound
}
func (s *fakePayloadCascade) ListTransitionMandatesByPayload(context.Context, string) ([]*models.TransitionMandate, error) {
	return nil, nil
}
func (s *fakePayloadCascade) UpdateTransitionMandate(context.Context, *models.TransitionMandate) error {
	return nil
}
func (s *fakePayloadCascade) DeleteTransitionMandate(context.Context, string) error { return nil }

type fakeInstanceCascade struct {
	statuses map[string]models.LifecycleStatus
}

func (s *fakeInstanceCascade) Save(context.Context, dataInstanceRepo.SaveDataInstanceDTO) (*models.DataInstance, error) {
	return nil, nil
}
func (s *fakeInstanceCascade) FindByID(ctx context.Context, id string) (*models.DataInstance, error) {
	return s.FindInstanceByID(ctx, id)
}
func (s *fakeInstanceCascade) FindByFilter(context.Context, dataInstanceRepo.DataInstanceFilter) (*repositories.PaginationDTO[*models.DataInstance], error) {
	return &repositories.PaginationDTO[*models.DataInstance]{}, nil
}
func (s *fakeInstanceCascade) Update(context.Context, dataInstanceRepo.SaveDataInstanceDTO) error {
	return nil
}
func (s *fakeInstanceCascade) Delete(context.Context, string) error                       { return nil }
func (s *fakeInstanceCascade) CreateInstance(context.Context, *models.DataInstance) error { return nil }
func (s *fakeInstanceCascade) FindInstanceByID(context.Context, string) (*models.DataInstance, error) {
	return nil, models.ErrNotFound
}
func (s *fakeInstanceCascade) FindInstanceBySourceAndPayload(context.Context, string, string) (*models.DataInstance, error) {
	return nil, models.ErrNotFound
}
func (s *fakeInstanceCascade) ListInstancesByDataModel(context.Context, string, bool) ([]*models.DataInstance, error) {
	return nil, nil
}
func (s *fakeInstanceCascade) UpdateInstance(context.Context, *models.DataInstance) error { return nil }
func (s *fakeInstanceCascade) UpdateInstancesStatusByDataModel(_ context.Context, dmID string, _, toStatus models.LifecycleStatus, _ *time.Time, _ time.Time) error {
	s.statuses[dmID] = toStatus
	return nil
}
func (s *fakeInstanceCascade) ReserveUniqueValue(context.Context, *models.UniqueValueReservation) error {
	return nil
}
func (s *fakeInstanceCascade) DeleteUniqueReservationsByInstanceAndField(context.Context, string, string) error {
	return nil
}
func (s *fakeInstanceCascade) CreateAppliedMandate(context.Context, *models.AppliedMandate) error {
	return nil
}
func (s *fakeInstanceCascade) ListAppliedMandatesByInstance(context.Context, string) ([]*models.AppliedMandate, error) {
	return nil, nil
}

func TestOwnershipTransferAndDeleteRestoreCeremony(t *testing.T) {
	ctx := context.Background()
	merchants := &fakeMerchantStore{
		merchants: map[string]*models.Merchant{
			"m1": {ID: "m1", Status: models.MerchantStatusActive},
			"m2": {ID: "m2", Status: models.MerchantStatusActive},
		},
	}
	dmStore := newFakeDMStore()
	plCascade := &fakePayloadCascade{statuses: make(map[string]models.LifecycleStatus)}
	diCascade := &fakeInstanceCascade{statuses: make(map[string]models.LifecycleStatus)}

	svc := datamodel.NewService(dmStore, merchants, plCascade, diCascade, &fakeTx{})

	dm, err := svc.CreateDataModel(ctx, "m1", datamodel.CreateDataModelRequest{Name: "Orders"})
	if err != nil {
		t.Fatalf("CreateDataModel failed: %v", err)
	}

	// Non-owner cannot read
	if _, err := svc.GetDataModel(ctx, "m2", dm.ID); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for non-owner, got %v", err)
	}

	// Propose transfer m1 -> m2
	tr, err := svc.ProposeOwnershipTransfer(ctx, "m1", datamodel.ProposeTransferRequest{
		DataModelID: dm.ID,
		ToOwnerID:   "m2",
	})
	if err != nil {
		t.Fatalf("ProposeOwnershipTransfer failed: %v", err)
	}

	// Delete blocked while transfer pending
	if _, err := svc.InitiateDeleteDataModel(ctx, "m1", dm.ID); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("expected ErrConflict when deleting with pending transfer, got %v", err)
	}

	// Receiving owner accepts
	if _, err := svc.AcceptOwnershipTransfer(ctx, "m2", tr.ID); err != nil {
		t.Fatalf("AcceptOwnershipTransfer failed: %v", err)
	}

	// m1 lost access, m2 gained access
	if _, err := svc.GetDataModel(ctx, "m1", dm.ID); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("expected previous owner m1 to lose access, got %v", err)
	}
	if _, err := svc.GetDataModel(ctx, "m2", dm.ID); err != nil {
		t.Fatalf("expected new owner m2 to have access, got %v", err)
	}

	// Ownership history has 2 periods
	hist, err := svc.ListOwnershipHistory(ctx, "m2", dm.ID)
	if err != nil || len(hist) != 2 || hist[0].EndedAt == nil || hist[1].EndedAt != nil {
		t.Fatalf("expected 2 ownership history periods (first closed, second active), got %+v err=%v", hist, err)
	}

	// Two-step delete ceremony (one-time token)
	delChallenge, err := svc.InitiateDeleteDataModel(ctx, "m2", dm.ID)
	if err != nil {
		t.Fatalf("InitiateDeleteDataModel failed: %v", err)
	}
	if err := svc.ConfirmDeleteDataModel(ctx, "m2", dm.ID, delChallenge.ConfirmationToken); err != nil {
		t.Fatalf("ConfirmDeleteDataModel failed: %v", err)
	}
	// Reusing token fails
	if err := svc.ConfirmDeleteDataModel(ctx, "m2", dm.ID, delChallenge.ConfirmationToken); err == nil {
		t.Fatalf("expected confirmation token reuse to fail")
	}
	if plCascade.statuses[dm.ID] != models.StatusDeleted || diCascade.statuses[dm.ID] != models.StatusDeleted {
		t.Fatalf("expected cascade soft delete to payloads and instances")
	}

	// Two-step restore ceremony
	restChallenge, err := svc.InitiateRestoreDataModel(ctx, "m2", dm.ID)
	if err != nil {
		t.Fatalf("InitiateRestoreDataModel failed: %v", err)
	}
	if err := svc.ConfirmRestoreDataModel(ctx, "m2", dm.ID, restChallenge.ConfirmationToken); err != nil {
		t.Fatalf("ConfirmRestoreDataModel failed: %v", err)
	}
	if plCascade.statuses[dm.ID] != models.StatusActive || diCascade.statuses[dm.ID] != models.StatusActive {
		t.Fatalf("expected cascade restore to payloads and instances")
	}
}
