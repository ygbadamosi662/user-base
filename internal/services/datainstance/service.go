package datainstance

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"user-base/internal/models"
	"user-base/internal/services/media"
	"user-base/internal/storage/repositories"
	dataInstanceRepo "user-base/internal/storage/repositories/data_instance"
	dataModelRepo "user-base/internal/storage/repositories/data_model"
	payloadRepo "user-base/internal/storage/repositories/payload"
)

const (
	defaultPageLimit = 20
	maxPageLimit     = 100
	maxExpandDepth   = 10
)

// Service manages DataInstance lifecycle, validation, references, and generic querying.
type Service struct {
	instanceStore dataInstanceRepo.DataInstanceStore
	dmStore       dataModelRepo.DataModelStore
	payloadStore  payloadRepo.PayloadStore
	mediaProvider media.MediaStorageProvider
	txMgr         repositories.TxManager
	nowFn         func() time.Time
}

// NewService creates a new datainstance Service.
func NewService(
	instanceStore dataInstanceRepo.DataInstanceStore,
	dmStore dataModelRepo.DataModelStore,
	payloadStore payloadRepo.PayloadStore,
	mediaProvider media.MediaStorageProvider,
	txMgr repositories.TxManager,
) *Service {
	return &Service{
		instanceStore: instanceStore,
		dmStore:       dmStore,
		payloadStore:  payloadStore,
		mediaProvider: mediaProvider,
		txMgr:         txMgr,
		nowFn:         time.Now,
	}
}

// CreateRequest holds inputs for creating a DataInstance.
type CreateRequest struct {
	DataModelID string         `json:"data_model_id"`
	PayloadID   string         `json:"payload_id,omitempty"`
	Data        map[string]any `json:"data"`
}

// Create validates and persists a new DataInstance atomically with unique value reservations.
func (s *Service) Create(ctx context.Context, callerID string, req CreateRequest) (*models.DataInstance, error) {
	dm, p, err := s.resolveOwnedActiveModelAndPayload(ctx, callerID, req.DataModelID, req.PayloadID)
	if err != nil {
		return nil, err
	}

	verrs := &models.ValidationErrors{}
	storedData := make(map[string]any, len(p.Fields))
	var reservations []*models.UniqueValueReservation

	now := s.nowFn().UTC()
	instID := uuid.NewString()

	for _, f := range p.Fields {
		sid := f.EffectiveStableID()
		rawVal, provided := req.Data[f.Name]
		if !provided || isEmptyValue(rawVal) {
			if f.DefaultValue != nil && !isEmptyValue(f.DefaultValue) {
				rawVal = f.DefaultValue
			} else if f.Required {
				verrs.Add(f.Name, "required", fmt.Sprintf("field %q is required", f.Name))
				continue
			} else {
				storedData[sid] = nil
				continue
			}
		}

		normVal, valErr := validateAndNormalizeValue(f, rawVal, s.mediaProvider)
		if valErr != nil {
			verrs.Add(f.Name, "invalid_value", valErr.Error())
			continue
		}
		if f.FieldType == models.FieldTypeReference {
			ref, _ := parseDataReference(normVal)
			if refErr := s.verifyReferenceTarget(ctx, ref); refErr != nil {
				verrs.Add(f.Name, "invalid_reference", refErr.Error())
				continue
			}
		}

		storedData[sid] = normVal
		if f.IsUnique {
			reservations = append(reservations, &models.UniqueValueReservation{
				ID:              uuid.NewString(),
				DataModelID:     dm.ID,
				FieldID:         sid,
				DataInstanceID:  instID,
				NormalizedValue: normalizeUniqueValue(f, normVal),
				CreatedAt:       now,
			})
		}
	}

	if verrs.HasErrors() {
		return nil, verrs
	}

	inst := &models.DataInstance{
		ID:           instID,
		DataModelID:  dm.ID,
		PayloadID:    p.ID,
		Transitioned: true,
		Data:         storedData,
		Status:       models.StatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.instanceStore.CreateInstance(txCtx, inst); err != nil {
			return err
		}
		for _, res := range reservations {
			if err := s.instanceStore.ReserveUniqueValue(txCtx, res); err != nil {
				if errors.Is(err, models.ErrConflict) {
					return fmt.Errorf("unique constraint violation: %w", models.ErrConflict)
				}
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return s.projectInstance(ctx, callerID, inst, p, nil, nil, map[string]bool{inst.ID: true}, 0)
}

// GetRequest holds inputs for retrieving a single DataInstance.
type GetRequest struct {
	DataModelID    string                        `json:"data_model_id"`
	DataInstanceID string                        `json:"data_instance_id"`
	VersionAware   bool                          `json:"version_aware,omitempty"`
	Fields         []string                      `json:"fields,omitempty"`
	Expand         map[string]*models.ExpandNode `json:"expand,omitempty"`
}

// Get retrieves a single active DataInstance scoped to callerID's owned DataModel.
func (s *Service) Get(ctx context.Context, callerID string, req GetRequest) (*models.DataInstance, error) {
	dm, err := s.requireOwnedActiveDataModel(ctx, callerID, req.DataModelID)
	if err != nil {
		return nil, err
	}
	inst, err := s.instanceStore.FindInstanceByID(ctx, strings.TrimSpace(req.DataInstanceID))
	if err != nil {
		return nil, err
	}
	if inst.DataModelID != dm.ID {
		return nil, fmt.Errorf("DataInstance %s does not belong to DataModel %s: %w", inst.ID, dm.ID, models.ErrNotFound)
	}
	if inst.Status != models.StatusActive {
		return nil, fmt.Errorf("DataInstance %s is deleted: %w", inst.ID, models.ErrNotFound)
	}
	if !req.VersionAware && dm.PayloadConfig.ConfiguredPayloadVersion != nil && inst.PayloadID != *dm.PayloadConfig.ConfiguredPayloadVersion {
		if dm.PayloadConfig.HasAutoTransitionPoint(models.InteractionGet) {
			trRes, trErr := s.transitionInstanceInternal(ctx, callerID, TransitionRequest{
				DataModelID:          dm.ID,
				SourceDataInstanceID: inst.ID,
			}, false)
			if trErr != nil {
				return nil, trErr
			}
			return trRes.TargetInstance, nil
		}
		return nil, fmt.Errorf("DataInstance %s belongs to historical Payload %s (configured=%s); use version_aware=true or transition: %w",
			inst.ID, inst.PayloadID, *dm.PayloadConfig.ConfiguredPayloadVersion, models.ErrConflict)
	}
	p, err := s.payloadStore.FindPayloadByID(ctx, inst.PayloadID)
	if err != nil {
		return nil, err
	}
	return s.projectInstance(ctx, callerID, inst, p, req.Fields, req.Expand, map[string]bool{inst.ID: true}, 0)
}

// UpdateRequest holds inputs for updating a DataInstance.
type UpdateRequest struct {
	DataModelID    string         `json:"data_model_id"`
	DataInstanceID string         `json:"data_instance_id"`
	VersionAware   bool           `json:"version_aware,omitempty"`
	Data           map[string]any `json:"data"`
}

// UpdateResult returns either the updated DataInstance or, when automatic transitioning occurred, both source and target.
type UpdateResult struct {
	TransitionedOccurred bool                 `json:"transition_occurred"`
	DataInstance         *models.DataInstance `json:"data_instance,omitempty"`
	SourceInstance       *models.DataInstance `json:"source_instance,omitempty"`
	TargetInstance       *models.DataInstance `json:"target_instance,omitempty"`
}

// Update validates the resulting DataInstance state atomically and updates unique reservations.
func (s *Service) Update(ctx context.Context, callerID string, req UpdateRequest) (*models.DataInstance, error) {
	res, err := s.UpdateWithTransition(ctx, callerID, req)
	if err != nil {
		return nil, err
	}
	if res.TransitionedOccurred {
		return res.TargetInstance, nil
	}
	return res.DataInstance, nil
}

// UpdateWithTransition updates a DataInstance and returns both source and target if automatic transitioning occurred.
func (s *Service) UpdateWithTransition(ctx context.Context, callerID string, req UpdateRequest) (*UpdateResult, error) {
	dm, err := s.requireOwnedActiveDataModel(ctx, callerID, req.DataModelID)
	if err != nil {
		return nil, err
	}
	inst, err := s.instanceStore.FindInstanceByID(ctx, strings.TrimSpace(req.DataInstanceID))
	if err != nil {
		return nil, err
	}
	if inst.DataModelID != dm.ID {
		return nil, fmt.Errorf("DataInstance %s does not belong to DataModel %s: %w", inst.ID, dm.ID, models.ErrNotFound)
	}
	if inst.Status != models.StatusActive {
		return nil, fmt.Errorf("cannot update deleted DataInstance: %w", models.ErrConflict)
	}
	if !req.VersionAware && dm.PayloadConfig.ConfiguredPayloadVersion != nil && inst.PayloadID != *dm.PayloadConfig.ConfiguredPayloadVersion {
		if dm.PayloadConfig.HasAutoTransitionPoint(models.InteractionUpdate) {
			trRes, trErr := s.transitionInstanceInternal(ctx, callerID, TransitionRequest{
				DataModelID:          dm.ID,
				SourceDataInstanceID: inst.ID,
				UpdateData:           req.Data,
			}, true)
			if trErr != nil {
				return nil, trErr
			}
			return &UpdateResult{
				TransitionedOccurred: true,
				SourceInstance:       trRes.SourceInstance,
				TargetInstance:       trRes.TargetInstance,
			}, nil
		}
		return nil, fmt.Errorf("DataInstance %s belongs to historical Payload %s (configured=%s); use version_aware=true or transition: %w",
			inst.ID, inst.PayloadID, *dm.PayloadConfig.ConfiguredPayloadVersion, models.ErrConflict)
	}
	p, err := s.payloadStore.FindPayloadByID(ctx, inst.PayloadID)
	if err != nil {
		return nil, err
	}

	appliedMandateFieldSet, err := s.loadAppliedMandateFieldSet(ctx, inst, p)
	if err != nil {
		return nil, err
	}

	verrs := &models.ValidationErrors{}
	newData := make(map[string]any, len(p.Fields))
	type uniqueChange struct {
		field      models.Field
		stableID   string
		deleteOld  bool
		newReserve *models.UniqueValueReservation
	}
	var uniqueChanges []uniqueChange
	now := s.nowFn().UTC()

	for _, f := range p.Fields {
		sid := f.EffectiveStableID()
		existingVal := inst.Data[sid]
		submitted, provided := req.Data[f.Name]

		if provided && !f.CanBeEditedAfterCreation {
			if !valuesEqualForEditability(existingVal, submitted) {
				verrs.Add(f.Name, "not_editable", fmt.Sprintf("field %q cannot be edited after creation", f.Name))
				continue
			}
		}

		var candidate any
		if provided {
			if isEmptyValue(submitted) {
				candidate = nil
			} else {
				candidate = submitted
			}
		} else {
			candidate = existingVal
		}

		if isEmptyValue(candidate) {
			if f.Required {
				// Progressive update exception: only for incomplete transition-created instances where the missing field has an applied_mandate record.
				if !inst.Transitioned && appliedMandateFieldSet[f.ID] {
					newData[sid] = nil
					continue
				}
				verrs.Add(f.Name, "required", fmt.Sprintf("field %q is required and cannot be empty", f.Name))
				continue
			}
			newData[sid] = nil
			if f.IsUnique && !isEmptyValue(existingVal) {
				uniqueChanges = append(uniqueChanges, uniqueChange{field: f, stableID: sid, deleteOld: true})
			}
			continue
		}

		normVal, valErr := validateAndNormalizeValue(f, candidate, s.mediaProvider)
		if valErr != nil {
			verrs.Add(f.Name, "invalid_value", valErr.Error())
			continue
		}
		if provided && f.FieldType == models.FieldTypeReference {
			ref, _ := parseDataReference(normVal)
			if refErr := s.verifyReferenceTarget(ctx, ref); refErr != nil {
				verrs.Add(f.Name, "invalid_reference", refErr.Error())
				continue
			}
		}

		newData[sid] = normVal
		if f.IsUnique {
			oldNorm := ""
			if !isEmptyValue(existingVal) {
				oldNorm = normalizeUniqueValue(f, existingVal)
			}
			newNorm := normalizeUniqueValue(f, normVal)
			if oldNorm != newNorm {
				uniqueChanges = append(uniqueChanges, uniqueChange{
					field:     f,
					stableID:  sid,
					deleteOld: oldNorm != "",
					newReserve: &models.UniqueValueReservation{
						ID:              uuid.NewString(),
						DataModelID:     dm.ID,
						FieldID:         sid,
						DataInstanceID:  inst.ID,
						NormalizedValue: newNorm,
						CreatedAt:       now,
					},
				})
			}
		}
	}

	if verrs.HasErrors() {
		return nil, verrs
	}

	inst.Data = newData
	inst.UpdatedAt = now
	if !inst.Transitioned {
		evalErrs := s.evaluateAgainstPayload(ctx, inst, p)
		inst.Transitioned = !evalErrs.HasErrors()
	}

	if err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.instanceStore.UpdateInstance(txCtx, inst); err != nil {
			return err
		}
		for _, ch := range uniqueChanges {
			if ch.deleteOld {
				if err := s.instanceStore.DeleteUniqueReservationsByInstanceAndField(txCtx, inst.ID, ch.stableID); err != nil {
					return err
				}
			}
			if ch.newReserve != nil {
				if err := s.instanceStore.ReserveUniqueValue(txCtx, ch.newReserve); err != nil {
					if errors.Is(err, models.ErrConflict) {
						return fmt.Errorf("unique constraint violation on field %q: %w", ch.field.Name, models.ErrConflict)
					}
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	proj, err := s.projectInstance(ctx, callerID, inst, p, nil, nil, map[string]bool{inst.ID: true}, 0)
	if err != nil {
		return nil, err
	}
	return &UpdateResult{TransitionedOccurred: false, DataInstance: proj}, nil
}

func (s *Service) loadAppliedMandateFieldSet(ctx context.Context, inst *models.DataInstance, p *models.Payload) (map[string]bool, error) {
	if inst.Transitioned {
		return map[string]bool{}, nil
	}
	applied, err := s.instanceStore.ListAppliedMandatesByInstance(ctx, inst.ID)
	if err != nil {
		return nil, err
	}
	mandateToField := make(map[string]string, len(p.TransitionMandates))
	for _, m := range p.TransitionMandates {
		mandateToField[m.ID] = m.TargetFieldID
	}
	out := make(map[string]bool, len(applied))
	for _, am := range applied {
		if fid, ok := mandateToField[am.TransitionMandateID]; ok {
			out[fid] = true
		}
	}
	return out, nil
}

// SoftDelete soft-deletes a DataInstance while preserving its unique value reservations.
func (s *Service) SoftDelete(ctx context.Context, callerID, dataModelID, instanceID string) error {
	dm, err := s.requireOwnedActiveDataModel(ctx, callerID, dataModelID)
	if err != nil {
		return err
	}
	inst, err := s.instanceStore.FindInstanceByID(ctx, strings.TrimSpace(instanceID))
	if err != nil {
		return err
	}
	if inst.DataModelID != dm.ID {
		return fmt.Errorf("DataInstance %s does not belong to DataModel %s: %w", inst.ID, dm.ID, models.ErrNotFound)
	}
	if inst.Status == models.StatusDeleted {
		return fmt.Errorf("DataInstance is already deleted: %w", models.ErrConflict)
	}
	now := s.nowFn().UTC()
	inst.Status = models.StatusDeleted
	inst.DeletedAt = &now
	inst.UpdatedAt = now
	return s.instanceStore.UpdateInstance(ctx, inst)
}

// Query retrieves, filters (including nested reference paths), sorts, paginates, selects fields, and optionally expands references.
func (s *Service) Query(ctx context.Context, callerID string, req models.QueryDataInstancesRequest) (*models.QueryDataInstancesResult, error) {
	dm, p, err := s.resolveOwnedActiveModelAndPayload(ctx, callerID, req.DataModelID, req.PayloadID)
	if err != nil {
		return nil, err
	}

	all, err := s.instanceStore.ListInstancesByDataModel(ctx, dm.ID, false)
	if err != nil {
		return nil, err
	}

	var matched []*models.DataInstance
	for _, inst := range all {
		if !req.VersionAware && dm.PayloadConfig.ConfiguredPayloadVersion != nil {
			if inst.PayloadID != *dm.PayloadConfig.ConfiguredPayloadVersion {
				continue
			}
		} else if req.PayloadID != "" && inst.PayloadID != p.ID {
			continue
		}
		ok, err := s.matchesAllFilters(ctx, inst, p, req.Filters)
		if err != nil {
			return nil, err
		}
		if ok {
			matched = append(matched, inst)
		}
	}

	if len(req.Sort) > 0 {
		if err := s.sortInstances(ctx, matched, p, req.Sort); err != nil {
			return nil, err
		}
	}

	limit := req.Pagination.Limit
	if limit <= 0 {
		limit = defaultPageLimit
	}
	if limit > maxPageLimit {
		limit = maxPageLimit
	}
	offset := req.Pagination.Offset
	if offset < 0 {
		offset = 0
	}

	total := len(matched)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}

	page := matched[offset:end]
	projected := make([]*models.DataInstance, 0, len(page))
	for _, inst := range page {
		item, err := s.projectInstance(ctx, callerID, inst, p, req.Fields, req.Expand, map[string]bool{inst.ID: true}, 0)
		if err != nil {
			return nil, err
		}
		projected = append(projected, item)
	}

	return &models.QueryDataInstancesResult{
		Items:  projected,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	}, nil
}

func (s *Service) resolveOwnedActiveModelAndPayload(ctx context.Context, callerID, dataModelID, payloadID string) (*models.DataModel, *models.Payload, error) {
	dm, err := s.requireOwnedActiveDataModel(ctx, callerID, dataModelID)
	if err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(payloadID) != "" {
		p, err := s.payloadStore.FindPayloadByID(ctx, strings.TrimSpace(payloadID))
		if err != nil {
			return nil, nil, err
		}
		if p.DataModelID != dm.ID || p.Status != models.StatusActive {
			return nil, nil, fmt.Errorf("Payload %s does not belong to active DataModel %s: %w", p.ID, dm.ID, models.ErrValidation)
		}
		return dm, p, nil
	}
	if dm.PayloadConfig.ConfiguredPayloadVersion != nil && strings.TrimSpace(*dm.PayloadConfig.ConfiguredPayloadVersion) != "" {
		p, err := s.payloadStore.FindPayloadByID(ctx, strings.TrimSpace(*dm.PayloadConfig.ConfiguredPayloadVersion))
		if err != nil {
			return nil, nil, err
		}
		if p.DataModelID != dm.ID || p.Status != models.StatusActive {
			return nil, nil, fmt.Errorf("configured Payload %s is not active for DataModel %s: %w", p.ID, dm.ID, models.ErrValidation)
		}
		return dm, p, nil
	}
	payloads, err := s.payloadStore.ListPayloadsByDataModel(ctx, dm.ID, false)
	if err != nil {
		return nil, nil, err
	}
	if len(payloads) == 0 {
		return nil, nil, fmt.Errorf("DataModel %s has no active Payload: %w", dm.ID, models.ErrValidation)
	}
	return dm, payloads[0], nil
}

func (s *Service) requireOwnedActiveDataModel(ctx context.Context, callerID, dataModelID string) (*models.DataModel, error) {
	dm, err := s.dmStore.FindByID(ctx, strings.TrimSpace(dataModelID))
	if err != nil {
		return nil, err
	}
	if dm.OwnerID != callerID {
		return nil, fmt.Errorf("caller does not own DataModel %s: %w", dm.ID, models.ErrForbidden)
	}
	if dm.Status != models.StatusActive {
		return nil, fmt.Errorf("DataModel %s is deleted: %w", dm.ID, models.ErrConflict)
	}
	return dm, nil
}

func (s *Service) verifyReferenceTarget(ctx context.Context, ref models.DataReference) error {
	targetDM, err := s.dmStore.FindByID(ctx, ref.DataModelID)
	if err != nil {
		return fmt.Errorf("referenced DataModel %s not found: %w", ref.DataModelID, err)
	}
	if targetDM.Status != models.StatusActive {
		return fmt.Errorf("referenced DataModel %s is deleted", ref.DataModelID)
	}
	targetInst, err := s.instanceStore.FindInstanceByID(ctx, ref.DataInstanceID)
	if err != nil {
		return fmt.Errorf("referenced DataInstance %s not found: %w", ref.DataInstanceID, err)
	}
	if targetInst.Status != models.StatusActive {
		return fmt.Errorf("referenced DataInstance %s is deleted", ref.DataInstanceID)
	}
	if targetInst.DataModelID != ref.DataModelID {
		return fmt.Errorf("referenced DataInstance %s does not belong to DataModel %s", ref.DataInstanceID, ref.DataModelID)
	}
	if targetDM.PayloadConfig.ConfiguredPayloadVersion != nil && targetInst.PayloadID != *targetDM.PayloadConfig.ConfiguredPayloadVersion {
		return fmt.Errorf("referenced DataInstance %s is on Payload %s rather than configured Payload %s",
			ref.DataInstanceID, targetInst.PayloadID, *targetDM.PayloadConfig.ConfiguredPayloadVersion)
	}
	return nil
}

func (s *Service) projectInstance(
	ctx context.Context,
	callerID string,
	inst *models.DataInstance,
	p *models.Payload,
	selectedFields []string,
	expand map[string]*models.ExpandNode,
	visited map[string]bool,
	depth int,
) (*models.DataInstance, error) {
	selectedSet := make(map[string]bool, len(selectedFields))
	for _, f := range selectedFields {
		selectedSet[strings.TrimSpace(f)] = true
	}

	outData := make(map[string]any, len(p.Fields))
	for _, f := range p.Fields {
		if len(selectedSet) > 0 && !selectedSet[f.Name] {
			continue
		}
		rawVal, exists := inst.Data[f.EffectiveStableID()]
		if !exists || rawVal == nil {
			outData[f.Name] = nil
			continue
		}

		switch f.FieldType {
		case models.FieldTypeReference:
			resolved, err := s.resolveReferenceForRead(ctx, callerID, rawVal, expand[f.Name], visited, depth)
			if err != nil {
				return nil, err
			}
			outData[f.Name] = resolved
		case models.FieldTypeMedia:
			enriched, err := s.enrichMediaForRead(ctx, rawVal)
			if err != nil {
				return nil, err
			}
			outData[f.Name] = enriched
		default:
			outData[f.Name] = rawVal
		}
	}

	return &models.DataInstance{
		ID:                   inst.ID,
		DataModelID:          inst.DataModelID,
		PayloadID:            inst.PayloadID,
		SourceDataInstanceID: inst.SourceDataInstanceID,
		Transitioned:         inst.Transitioned,
		BehindConfigured:     inst.BehindConfigured,
		PayloadConfig:        inst.PayloadConfig,
		Data:                 outData,
		Status:               inst.Status,
		DeletedAt:            inst.DeletedAt,
		CreatedAt:            inst.CreatedAt,
		UpdatedAt:            inst.UpdatedAt,
	}, nil
}

func (s *Service) resolveReferenceForRead(
	ctx context.Context,
	callerID string,
	rawVal any,
	expandNode *models.ExpandNode,
	visited map[string]bool,
	depth int,
) (any, error) {
	ref, err := parseDataReference(rawVal)
	if err != nil {
		return rawVal, nil
	}

	targetInst, err := s.instanceStore.FindInstanceByID(ctx, ref.DataInstanceID)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return ref, nil
		}
		return nil, err
	}
	if targetInst.Status == models.StatusDeleted {
		return models.DeletedReferenceMarker(ref.DataModelID, ref.DataInstanceID), nil
	}

	if expandNode == nil || depth >= maxExpandDepth || visited[targetInst.ID] {
		return ref, nil
	}

	targetDM, err := s.dmStore.FindByID(ctx, ref.DataModelID)
	if err != nil {
		return nil, err
	}
	if targetDM.Status == models.StatusDeleted {
		return models.DeletedReferenceMarker(ref.DataModelID, ref.DataInstanceID), nil
	}
	if targetDM.PayloadConfig.ConfiguredPayloadVersion != nil && targetInst.PayloadID != *targetDM.PayloadConfig.ConfiguredPayloadVersion {
		targetInst.BehindConfigured = true
	}
	// Cross-owner references are never expanded by UserBase.
	if targetDM.OwnerID != callerID {
		return ref, nil
	}

	targetPayload, err := s.payloadStore.FindPayloadByID(ctx, targetInst.PayloadID)
	if err != nil {
		return nil, err
	}

	visited[targetInst.ID] = true
	defer delete(visited, targetInst.ID)

	return s.projectInstance(ctx, callerID, targetInst, targetPayload, expandNode.Fields, expandNode.Expand, visited, depth+1)
}

func (s *Service) enrichMediaForRead(ctx context.Context, rawVal any) (any, error) {
	if s.mediaProvider == nil {
		return rawVal, nil
	}
	mref, err := parseMediaReference(rawVal)
	if err != nil {
		return rawVal, nil
	}
	url, err := s.mediaProvider.PresignDownload(ctx, mref)
	if err != nil {
		return nil, err
	}
	mref.DownloadURL = url
	return mref, nil
}

func (s *Service) matchesAllFilters(ctx context.Context, inst *models.DataInstance, p *models.Payload, filters []models.QueryFilter) (bool, error) {
	for _, f := range filters {
		val, found, err := s.resolveFieldPathValue(ctx, inst, p, f.FieldPath, map[string]bool{inst.ID: true}, 0)
		if err != nil {
			return false, err
		}
		if !found {
			return false, nil
		}
		if !evaluatePredicate(val, f.Operator, f.Value) {
			return false, nil
		}
	}
	return true, nil
}

func (s *Service) resolveFieldPathValue(
	ctx context.Context,
	inst *models.DataInstance,
	p *models.Payload,
	fieldPath string,
	visited map[string]bool,
	depth int,
) (any, bool, error) {
	if depth > maxExpandDepth {
		return nil, false, fmt.Errorf("reference path depth limit exceeded: %w", models.ErrValidation)
	}
	parts := strings.Split(strings.TrimSpace(fieldPath), ".")
	if len(parts) == 0 || parts[0] == "" {
		return nil, false, nil
	}

	var matchedField *models.Field
	for i := range p.Fields {
		if p.Fields[i].Name == parts[0] {
			matchedField = &p.Fields[i]
			break
		}
	}
	if matchedField == nil {
		return nil, false, nil
	}

	val := inst.Data[matchedField.EffectiveStableID()]
	if len(parts) == 1 {
		return val, true, nil
	}
	if matchedField.FieldType != models.FieldTypeReference || val == nil {
		return nil, false, nil
	}
	ref, err := parseDataReference(val)
	if err != nil {
		return nil, false, nil
	}
	if visited[ref.DataInstanceID] {
		return nil, false, nil
	}
	targetInst, err := s.instanceStore.FindInstanceByID(ctx, ref.DataInstanceID)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if targetInst.Status != models.StatusActive {
		return nil, false, nil
	}
	targetPayload, err := s.payloadStore.FindPayloadByID(ctx, targetInst.PayloadID)
	if err != nil {
		return nil, false, err
	}
	visited[ref.DataInstanceID] = true
	defer delete(visited, ref.DataInstanceID)
	return s.resolveFieldPathValue(ctx, targetInst, targetPayload, strings.Join(parts[1:], "."), visited, depth+1)
}

func (s *Service) sortInstances(ctx context.Context, items []*models.DataInstance, p *models.Payload, sorts []models.SortSpec) error {
	if len(items) <= 1 {
		return nil
	}
	sortKeys := make(map[string][]any, len(items))
	for _, inst := range items {
		keys := make([]any, len(sorts))
		for i, sp := range sorts {
			val, _, err := s.resolveFieldPathValue(ctx, inst, p, sp.FieldPath, map[string]bool{inst.ID: true}, 0)
			if err != nil {
				return err
			}
			keys[i] = val
		}
		sortKeys[inst.ID] = keys
	}

	sort.SliceStable(items, func(i, j int) bool {
		ki := sortKeys[items[i].ID]
		kj := sortKeys[items[j].ID]
		for idx, sp := range sorts {
			cmp := compareValues(ki[idx], kj[idx])
			if cmp == 0 {
				continue
			}
			if sp.Direction == models.SortDesc {
				return cmp > 0
			}
			return cmp < 0
		}
		return false
	})
	return nil
}

func evaluatePredicate(actual any, op models.FilterOperator, expected any) bool {
	switch op {
	case models.FilterOpEq, "":
		return compareValues(actual, expected) == 0
	case models.FilterOpNeq:
		return compareValues(actual, expected) != 0
	case models.FilterOpGt:
		return compareValues(actual, expected) > 0
	case models.FilterOpGte:
		return compareValues(actual, expected) >= 0
	case models.FilterOpLt:
		return compareValues(actual, expected) < 0
	case models.FilterOpLte:
		return compareValues(actual, expected) <= 0
	case models.FilterOpIn:
		list, ok := expected.([]any)
		if !ok {
			if sl, okStr := expected.([]string); okStr {
				for _, item := range sl {
					if compareValues(actual, item) == 0 {
						return true
					}
				}
			}
			return false
		}
		for _, item := range list {
			if compareValues(actual, item) == 0 {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func compareValues(a, b any) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil {
		return -1
	}
	if b == nil {
		return 1
	}
	if fa, okA := toFloat64(a); okA {
		if fb, okB := toFloat64(b); okB {
			switch {
			case fa < fb:
				return -1
			case fa > fb:
				return 1
			default:
				return 0
			}
		}
	}
	sa := fmt.Sprintf("%v", a)
	sb := fmt.Sprintf("%v", b)
	return strings.Compare(sa, sb)
}

func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, true
	case bool:
		if n {
			return 1, true
		}
		return 0, true
	default:
		return 0, false
	}
}

func valuesEqualForEditability(existing, submitted any) bool {
	if isEmptyValue(existing) && isEmptyValue(submitted) {
		return true
	}
	if fa, okA := toFloat64(existing); okA {
		if fb, okB := toFloat64(submitted); okB {
			return fa == fb
		}
	}
	return reflect.DeepEqual(existing, submitted)
}
