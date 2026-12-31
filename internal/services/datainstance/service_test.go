package datainstance_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"user-base/internal/models"
	"user-base/internal/services/datainstance"
	"user-base/internal/services/media"
	"user-base/internal/storage/repositories"
	dataInstanceRepo "user-base/internal/storage/repositories/data_instance"
	dataModelRepo "user-base/internal/storage/repositories/data_model"
	payloadRepo "user-base/internal/storage/repositories/payload"
)

type fakeTx struct{}

func (f *fakeTx) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type memDMStore struct {
	dms map[string]*models.DataModel
}

func (s *memDMStore) Create(_ context.Context, dm *models.DataModel) error { return nil }
func (s *memDMStore) FindByID(_ context.Context, id string) (*models.DataModel, error) {
	dm, ok := s.dms[id]
	if !ok {
		return nil, models.ErrNotFound
	}
	cp := *dm
	return &cp, nil
}
func (s *memDMStore) ListByOwner(context.Context, string, bool, int, int) ([]*models.DataModel, int, error) {
	return nil, 0, nil
}
func (s *memDMStore) Save(context.Context, dataModelRepo.SaveDataModelDTO) (*models.DataModel, error) {
	return nil, nil
}
func (s *memDMStore) FindByFilter(context.Context, dataModelRepo.DataModelFilter) (*repositories.PaginationDTO[*models.DataModel], error) {
	return &repositories.PaginationDTO[*models.DataModel]{}, nil
}
func (s *memDMStore) Update(context.Context, dataModelRepo.SaveDataModelDTO) error { return nil }
func (s *memDMStore) UpdateModel(context.Context, *models.DataModel) error         { return nil }
func (s *memDMStore) Delete(context.Context, string) error                         { return nil }
func (s *memDMStore) UpdatePayloadConfig(context.Context, string, models.PayloadConfiguration, time.Time) error {
	return nil
}
func (s *memDMStore) UpdateOwner(context.Context, string, string, time.Time) error     { return nil }
func (s *memDMStore) UpdateStatus(context.Context, string, models.LifecycleStatus, *time.Time, time.Time) error {
	return nil
}
func (s *memDMStore) CreateTransfer(context.Context, *models.OwnershipTransfer) error { return nil }
func (s *memDMStore) FindTransferByID(context.Context, string) (*models.OwnershipTransfer, error) {
	return nil, models.ErrNotFound
}
func (s *memDMStore) FindPendingTransferByDataModel(context.Context, string) (*models.OwnershipTransfer, error) {
	return nil, models.ErrNotFound
}
func (s *memDMStore) ListTransfersForMerchant(context.Context, string, int, int) ([]*models.OwnershipTransfer, int, error) {
	return nil, 0, nil
}
func (s *memDMStore) UpdateTransferStatus(context.Context, string, models.OwnershipTransferStatus, *time.Time, time.Time) error {
	return nil
}
func (s *memDMStore) CreateOwnershipHistory(context.Context, *models.OwnershipHistory) error {
	return nil
}
func (s *memDMStore) CloseActiveOwnershipHistory(context.Context, string, time.Time) error {
	return nil
}
func (s *memDMStore) ListOwnershipHistory(context.Context, string) ([]*models.OwnershipHistory, error) {
	return nil, nil
}
func (s *memDMStore) CreateChallenge(context.Context, *models.ConfirmationChallenge) error { return nil }
func (s *memDMStore) FindChallengeByTokenHash(context.Context, string) (*models.ConfirmationChallenge, error) {
	return nil, models.ErrNotFound
}
func (s *memDMStore) MarkChallengeConsumed(context.Context, string, time.Time) error { return nil }
func (s *memDMStore) CreateAuditEvent(context.Context, *models.AuditEvent) error     { return nil }

type memPayloadStore struct {
	payloads map[string]*models.Payload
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
func (s *memPayloadStore) CreatePayload(context.Context, *models.Payload) error     { return nil }
func (s *memPayloadStore) FindPayloadByID(_ context.Context, id string) (*models.Payload, error) {
	p, ok := s.payloads[id]
	if !ok {
		return nil, models.ErrNotFound
	}
	return p, nil
}
func (s *memPayloadStore) ListPayloadsByDataModel(_ context.Context, dmID string, _ bool) ([]*models.Payload, error) {
	var out []*models.Payload
	for _, p := range s.payloads {
		if p.DataModelID == dmID && p.Status == models.StatusActive {
			out = append(out, p)
		}
	}
	return out, nil
}
func (s *memPayloadStore) UpdatePayload(context.Context, *models.Payload) error { return nil }
func (s *memPayloadStore) VersionPayload(context.Context, string, int, time.Time, time.Time) error {
	return nil
}
func (s *memPayloadStore) NextPayloadVersion(context.Context, string) (int, error) { return 1, nil }
func (s *memPayloadStore) SoftDeletePayload(context.Context, string, time.Time, time.Time) error {
	return nil
}
func (s *memPayloadStore) UpdatePayloadsStatusByDataModel(context.Context, string, models.LifecycleStatus, models.LifecycleStatus, *time.Time, time.Time) error {
	return nil
}
func (s *memPayloadStore) CreateField(context.Context, *models.Field) error { return nil }
func (s *memPayloadStore) FindFieldByID(context.Context, string) (*models.Field, error) {
	return nil, models.ErrNotFound
}
func (s *memPayloadStore) ListFieldsByPayload(context.Context, string) ([]*models.Field, error) {
	return nil, nil
}
func (s *memPayloadStore) UpdateField(context.Context, *models.Field) error { return nil }
func (s *memPayloadStore) ReorderFields(context.Context, string, map[string]int, time.Time) error {
	return nil
}
func (s *memPayloadStore) SoftDeleteField(context.Context, string, time.Time) error { return nil }
func (s *memPayloadStore) CreateTransitionMandate(context.Context, *models.TransitionMandate) error {
	return nil
}
func (s *memPayloadStore) FindTransitionMandateByID(context.Context, string) (*models.TransitionMandate, error) {
	return nil, models.ErrNotFound
}
func (s *memPayloadStore) ListTransitionMandatesByPayload(context.Context, string) ([]*models.TransitionMandate, error) {
	return nil, nil
}
func (s *memPayloadStore) UpdateTransitionMandate(context.Context, *models.TransitionMandate) error {
	return nil
}
func (s *memPayloadStore) DeleteTransitionMandate(context.Context, string) error { return nil }

type memInstanceStore struct {
	mu              sync.Mutex
	instances       map[string]*models.DataInstance
	reservations    map[string]*models.UniqueValueReservation
	appliedMandates map[string][]*models.AppliedMandate
}

func newMemInstanceStore() *memInstanceStore {
	return &memInstanceStore{
		instances:       make(map[string]*models.DataInstance),
		reservations:    make(map[string]*models.UniqueValueReservation),
		appliedMandates: make(map[string][]*models.AppliedMandate),
	}
}

func (s *memInstanceStore) Save(context.Context, dataInstanceRepo.SaveDataInstanceDTO) (*models.DataInstance, error) {
	return nil, nil
}
func (s *memInstanceStore) FindByID(ctx context.Context, id string) (*models.DataInstance, error) {
	return s.FindInstanceByID(ctx, id)
}
func (s *memInstanceStore) FindByFilter(context.Context, dataInstanceRepo.DataInstanceFilter) (*repositories.PaginationDTO[*models.DataInstance], error) {
	return &repositories.PaginationDTO[*models.DataInstance]{}, nil
}
func (s *memInstanceStore) Update(context.Context, dataInstanceRepo.SaveDataInstanceDTO) error {
	return nil
}
func (s *memInstanceStore) Delete(context.Context, string) error { return nil }
func (s *memInstanceStore) CreateInstance(_ context.Context, inst *models.DataInstance) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *inst
	s.instances[inst.ID] = &cp
	return nil
}
func (s *memInstanceStore) FindInstanceByID(_ context.Context, id string) (*models.DataInstance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inst, ok := s.instances[id]
	if !ok {
		return nil, models.ErrNotFound
	}
	cp := *inst
	return &cp, nil
}
func (s *memInstanceStore) FindInstanceBySourceAndPayload(_ context.Context, sourceID, payloadID string) (*models.DataInstance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, inst := range s.instances {
		if inst.SourceDataInstanceID != nil && *inst.SourceDataInstanceID == sourceID && inst.PayloadID == payloadID {
			cp := *inst
			return &cp, nil
		}
	}
	return nil, models.ErrNotFound
}
func (s *memInstanceStore) ListInstancesByDataModel(_ context.Context, dmID string, includeDeleted bool) ([]*models.DataInstance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*models.DataInstance
	for _, inst := range s.instances {
		if inst.DataModelID == dmID && (includeDeleted || inst.Status == models.StatusActive) {
			cp := *inst
			out = append(out, &cp)
		}
	}
	return out, nil
}
func (s *memInstanceStore) UpdateInstance(_ context.Context, inst *models.DataInstance) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *inst
	s.instances[inst.ID] = &cp
	return nil
}
func (s *memInstanceStore) UpdateInstancesStatusByDataModel(context.Context, string, models.LifecycleStatus, models.LifecycleStatus, *time.Time, time.Time) error {
	return nil
}
func (s *memInstanceStore) ReserveUniqueValue(_ context.Context, res *models.UniqueValueReservation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := res.DataModelID + "|" + res.FieldID + "|" + res.NormalizedValue
	if _, exists := s.reservations[key]; exists {
		return models.ErrConflict
	}
	s.reservations[key] = res
	return nil
}
func (s *memInstanceStore) DeleteUniqueReservationsByInstanceAndField(_ context.Context, instID, fieldID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.reservations {
		if v.DataInstanceID == instID && v.FieldID == fieldID {
			delete(s.reservations, k)
		}
	}
	return nil
}
func (s *memInstanceStore) CreateAppliedMandate(_ context.Context, am *models.AppliedMandate) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appliedMandates[am.DataInstanceID] = append(s.appliedMandates[am.DataInstanceID], am)
	return nil
}
func (s *memInstanceStore) ListAppliedMandatesByInstance(_ context.Context, instID string) ([]*models.AppliedMandate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*models.AppliedMandate(nil), s.appliedMandates[instID]...), nil
}

func TestValidationDefaultsUniquenessAndSoftDelete(t *testing.T) {
	ctx := context.Background()
	dmStore := &memDMStore{
		dms: map[string]*models.DataModel{
			"dm_cust": {ID: "dm_cust", OwnerID: "m1", Status: models.StatusActive},
		},
	}
	plStore := &memPayloadStore{
		payloads: map[string]*models.Payload{
			"pl_cust": {
				ID:          "pl_cust",
				DataModelID: "dm_cust",
				Status:      models.StatusActive,
				Fields: []models.Field{
					{ID: "f_email", Name: "email", FieldType: models.FieldTypeShortText, Required: true, IsUnique: true, CanBeEditedAfterCreation: false},
					{ID: "f_age", Name: "age", FieldType: models.FieldTypeNumber, Required: true, CanBeEditedAfterCreation: true},
					{ID: "f_active", Name: "is_vip", FieldType: models.FieldTypeYesNo, Required: true, CanBeEditedAfterCreation: true},
					{ID: "f_tier", Name: "tier", FieldType: models.FieldTypeSingleChoice, DefaultValue: "standard", TypeConfig: models.FieldTypeConfig{Choices: []string{"standard", "pro"}}, CanBeEditedAfterCreation: true},
				},
			},
		},
	}
	instStore := newMemInstanceStore()
	mediaProv, _ := media.NewS3MediaProvider(ctx, media.S3Config{})
	svc := datainstance.NewService(instStore, dmStore, plStore, mediaProv, &fakeTx{})

	// 1. Integer 0 and Boolean false are valid populated values; default applied for tier
	created, err := svc.Create(ctx, "m1", datainstance.CreateRequest{
		DataModelID: "dm_cust",
		Data: map[string]any{
			"email":  "  Alice@Example.COM ",
			"age":    0,
			"is_vip": false,
		},
	})
	if err != nil {
		t.Fatalf("expected valid creation with 0 and false, got %v", err)
	}
	if created.Data["tier"] != "standard" {
		t.Fatalf("expected default tier=standard, got %v", created.Data["tier"])
	}
	if created.Data["email"] != "  Alice@Example.COM " {
		t.Fatalf("expected original submitted email to be preserved, got %v", created.Data["email"])
	}

	// 2. Decimal rejected for Number field
	if _, err := svc.Create(ctx, "m1", datainstance.CreateRequest{
		DataModelID: "dm_cust",
		Data:        map[string]any{"email": "bob@example.com", "age": 12.5, "is_vip": true},
	}); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation for decimal in number field, got %v", err)
	}

	// 3. Unique normalization conflict (case-insensitive + trimmed)
	if _, err := svc.Create(ctx, "m1", datainstance.CreateRequest{
		DataModelID: "dm_cust",
		Data:        map[string]any{"email": "alice@example.com", "age": 20, "is_vip": true},
	}); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("expected ErrConflict for normalized duplicate email, got %v", err)
	}

	// 4. Non-editable field cannot be changed on update
	if _, err := svc.Update(ctx, "m1", datainstance.UpdateRequest{
		DataModelID:    "dm_cust",
		DataInstanceID: created.ID,
		Data:           map[string]any{"email": "new@example.com"},
	}); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation when editing non-editable field, got %v", err)
	}

	// 5. Soft delete does NOT release unique value reservation
	if err := svc.SoftDelete(ctx, "m1", "dm_cust", created.ID); err != nil {
		t.Fatalf("SoftDelete failed: %v", err)
	}
	if _, err := svc.Create(ctx, "m1", datainstance.CreateRequest{
		DataModelID: "dm_cust",
		Data:        map[string]any{"email": "ALICE@EXAMPLE.COM", "age": 30, "is_vip": true},
	}); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("expected ErrConflict because deleted instance still reserves unique value, got %v", err)
	}
}

func TestReferencesNestedFilteringAndCrossOwnerIsolation(t *testing.T) {
	ctx := context.Background()
	dmStore := &memDMStore{
		dms: map[string]*models.DataModel{
			"dm_cust":  {ID: "dm_cust", OwnerID: "m1", Status: models.StatusActive},
			"dm_order": {ID: "dm_order", OwnerID: "m1", Status: models.StatusActive},
			"dm_ext":   {ID: "dm_ext", OwnerID: "m2", Status: models.StatusActive},
		},
	}
	plStore := &memPayloadStore{
		payloads: map[string]*models.Payload{
			"pl_cust": {
				ID: "pl_cust", DataModelID: "dm_cust", Status: models.StatusActive,
				Fields: []models.Field{
					{ID: "fc_email", Name: "email", FieldType: models.FieldTypeShortText, Required: true},
				},
			},
			"pl_order": {
				ID: "pl_order", DataModelID: "dm_order", Status: models.StatusActive,
				Fields: []models.Field{
					{ID: "fo_num", Name: "order_no", FieldType: models.FieldTypeShortText, Required: true},
					{ID: "fo_cust", Name: "customer", FieldType: models.FieldTypeReference, Required: true},
					{ID: "fo_ext", Name: "external_ref", FieldType: models.FieldTypeReference},
				},
			},
			"pl_ext": {
				ID: "pl_ext", DataModelID: "dm_ext", Status: models.StatusActive,
				Fields: []models.Field{
					{ID: "fe_secret", Name: "secret", FieldType: models.FieldTypeShortText, Required: true},
				},
			},
		},
	}
	instStore := newMemInstanceStore()
	svc := datainstance.NewService(instStore, dmStore, plStore, nil, &fakeTx{})

	cust, err := svc.Create(ctx, "m1", datainstance.CreateRequest{
		DataModelID: "dm_cust",
		Data:        map[string]any{"email": "vip@shop.test"},
	})
	if err != nil {
		t.Fatalf("create customer failed: %v", err)
	}
	ext, err := svc.Create(ctx, "m2", datainstance.CreateRequest{
		DataModelID: "dm_ext",
		Data:        map[string]any{"secret": "hidden"},
	})
	if err != nil {
		t.Fatalf("create external failed: %v", err)
	}

	ord, err := svc.Create(ctx, "m1", datainstance.CreateRequest{
		DataModelID: "dm_order",
		Data: map[string]any{
			"order_no":     "ORD-100",
			"customer":     models.DataReference{DataModelID: "dm_cust", DataInstanceID: cust.ID},
			"external_ref": models.DataReference{DataModelID: "dm_ext", DataInstanceID: ext.ID},
		},
	})
	if err != nil {
		t.Fatalf("create order failed: %v", err)
	}

	// Recursive reference-path filtering: customer.email == vip@shop.test
	// Plus expansion: same-owner customer expands, cross-owner external_ref does NOT expand.
	qRes, err := svc.Query(ctx, "m1", models.QueryDataInstancesRequest{
		DataModelID: "dm_order",
		Filters: []models.QueryFilter{
			{FieldPath: "customer.email", Operator: models.FilterOpEq, Value: "vip@shop.test"},
		},
		Expand: map[string]*models.ExpandNode{
			"customer":     {Fields: []string{"email"}},
			"external_ref": {Fields: []string{"secret"}},
		},
	})
	if err != nil {
		t.Fatalf("Query failed: %v", err)
	}
	if len(qRes.Items) != 1 || qRes.Items[0].ID != ord.ID {
		t.Fatalf("expected 1 matching order, got %+v", qRes.Items)
	}
	expandedCust, ok := qRes.Items[0].Data["customer"].(*models.DataInstance)
	if !ok || expandedCust.Data["email"] != "vip@shop.test" {
		t.Fatalf("expected expanded same-owner customer, got %#v", qRes.Items[0].Data["customer"])
	}
	if _, isRef := qRes.Items[0].Data["external_ref"].(models.DataReference); !isRef {
		t.Fatalf("expected cross-owner reference to remain unexpanded DataReference, got %#v", qRes.Items[0].Data["external_ref"])
	}

	// Soft-deleting customer causes deleted-instance(...) marker on order retrieval
	if err := svc.SoftDelete(ctx, "m1", "dm_cust", cust.ID); err != nil {
		t.Fatalf("SoftDelete customer failed: %v", err)
	}
	gotOrd, err := svc.Get(ctx, "m1", datainstance.GetRequest{DataModelID: "dm_order", DataInstanceID: ord.ID})
	if err != nil {
		t.Fatalf("Get order failed: %v", err)
	}
	expectedMarker := models.DeletedReferenceMarker("dm_cust", cust.ID)
	if gotOrd.Data["customer"] != expectedMarker {
		t.Fatalf("expected %q, got %#v", expectedMarker, gotOrd.Data["customer"])
	}
}

func TestTransitionRefreshPayloadConfigAndEvaluate(t *testing.T) {
	ctx := context.Background()
	v1ID := "pl_v1"
	v2ID := "pl_v2"
	dmStore := &memDMStore{
		dms: map[string]*models.DataModel{
			"dm_1": {
				ID: "dm_1", OwnerID: "m1", Status: models.StatusActive,
				PayloadConfig: models.PayloadConfiguration{
					ConfiguredPayloadVersion: &v1ID,
				},
			},
		},
	}
	plStore := &memPayloadStore{
		payloads: map[string]*models.Payload{
			v1ID: {
				ID: v1ID, DataModelID: "dm_1", Versioned: true, Status: models.StatusActive,
				Fields: []models.Field{
					{ID: "f1_name", StableID: "s_name", Name: "name", FieldType: models.FieldTypeShortText, Required: true},
				},
			},
			v2ID: {
				ID: v2ID, DataModelID: "dm_1", Versioned: true, Status: models.StatusActive,
				Fields: []models.Field{
					{ID: "f2_name", StableID: "s_name", Name: "full_name", FieldType: models.FieldTypeShortText, Required: true, CanBeEditedAfterCreation: true},
					{ID: "f2_role", StableID: "s_role", Name: "role", FieldType: models.FieldTypeShortText, Required: true, CanBeEditedAfterCreation: true},
				},
				TransitionMandates: []models.TransitionMandate{
					{ID: "m_role", PayloadID: v2ID, TargetFieldID: "f2_role", Required: true},
				},
			},
		},
	}
	instStore := newMemInstanceStore()
	svc := datainstance.NewService(instStore, dmStore, plStore, nil, &fakeTx{})

	src, err := svc.Create(ctx, "m1", datainstance.CreateRequest{
		DataModelID: "dm_1", Data: map[string]any{"name": "Alice"},
	})
	if err != nil {
		t.Fatalf("Create src failed: %v", err)
	}
	if src.PayloadConfig != nil {
		t.Fatalf("expected non-transitioned PayloadConfig == nil, got %+v", src.PayloadConfig)
	}

	// Switch to v2 with mismatched UnconfiguredPayloadVersion -> must fail
	wrongUnconf := "other_pl"
	dmStore.dms["dm_1"].PayloadConfig = models.PayloadConfiguration{
		ConfiguredPayloadVersion:   &v2ID,
		UnconfiguredPayloadVersion: &wrongUnconf,
		ReadPayloadVersion:         &v1ID,
	}
	if _, err := svc.TransitionInstance(ctx, "m1", datainstance.TransitionRequest{
		DataModelID: "dm_1", SourceDataInstanceID: src.ID,
	}); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation for mismatched unconfigured_payload_version, got %v", err)
	}

	// Valid config -> transition succeeds with PayloadConfig snapshot and Transitioned=false
	dmStore.dms["dm_1"].PayloadConfig = models.PayloadConfiguration{
		ConfiguredPayloadVersion:   &v2ID,
		UnconfiguredPayloadVersion: &v1ID,
		ReadPayloadVersion:         &v1ID,
		AutoTransitionPoints:       []models.TransitionInteractionPoint{models.InteractionUpdate},
	}
	tr, err := svc.TransitionInstance(ctx, "m1", datainstance.TransitionRequest{
		DataModelID: "dm_1", SourceDataInstanceID: src.ID,
	})
	if err != nil {
		t.Fatalf("TransitionInstance failed: %v", err)
	}
	tgt := tr.TargetInstance
	if tgt.Transitioned || tgt.PayloadConfig == nil ||
		*tgt.PayloadConfig.ConfiguredPayloadVersion != v2ID ||
		*tgt.PayloadConfig.UnconfiguredPayloadVersion != v1ID {
		t.Fatalf("unexpected target transition state: %+v", tgt)
	}

	// Complete progressive update -> Transitioned=true
	doneInst, err := svc.Update(ctx, "m1", datainstance.UpdateRequest{
		DataModelID: "dm_1", DataInstanceID: tgt.ID, Data: map[string]any{"role": "owner"},
	})
	if err != nil || !doneInst.Transitioned {
		t.Fatalf("expected progressive update completion, got %+v err=%v", doneInst, err)
	}
}
