package payload

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"user-base/internal/models"
	"user-base/internal/storage/repositories"
	dataModelRepo "user-base/internal/storage/repositories/data_model"
	payloadRepo "user-base/internal/storage/repositories/payload"
)

// Service manages unversioned Payloads, Fields, versioning, cloning, and TransitionMandates.
type Service struct {
	payloadStore payloadRepo.PayloadStore
	dmStore      dataModelRepo.DataModelStore
	txMgr        repositories.TxManager
	nowFn        func() time.Time
}

// NewService creates a new payload Service.
func NewService(payloadStore payloadRepo.PayloadStore, dmStore dataModelRepo.DataModelStore, txMgr repositories.TxManager) *Service {
	return &Service{
		payloadStore: payloadStore,
		dmStore:      dmStore,
		txMgr:        txMgr,
		nowFn:        time.Now,
	}
}

// CreatePayloadRequest defines inputs for creating an unversioned Payload.
type CreatePayloadRequest struct {
	DataModelID string `json:"data_model_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// CreatePayload creates an unversioned Payload under an active DataModel owned by callerID.
func (s *Service) CreatePayload(ctx context.Context, callerID string, req CreatePayloadRequest) (*models.Payload, error) {
	dm, err := s.requireOwnedActiveDataModel(ctx, callerID, req.DataModelID)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		verrs := &models.ValidationErrors{}
		verrs.Add("name", "required", "Payload name is required")
		return nil, verrs
	}

	now := s.nowFn().UTC()
	p := &models.Payload{
		ID:          uuid.NewString(),
		DataModelID: dm.ID,
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		Versioned:   false,
		Fields:      []models.Field{},
		Status:      models.StatusActive,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.payloadStore.CreatePayload(ctx, p); err != nil {
		return nil, fmt.Errorf("create payload: %w", err)
	}
	return p, nil
}

// GetPayload retrieves a Payload owned by callerID.
func (s *Service) GetPayload(ctx context.Context, callerID, payloadID string) (*models.Payload, error) {
	p, err := s.payloadStore.FindPayloadByID(ctx, strings.TrimSpace(payloadID))
	if err != nil {
		return nil, err
	}
	if _, err := s.requireOwnedDataModel(ctx, callerID, p.DataModelID); err != nil {
		return nil, err
	}
	return p, nil
}

// ListPayloads lists Payloads for an owned DataModel.
func (s *Service) ListPayloads(ctx context.Context, callerID, dataModelID string, includeDeleted bool) ([]*models.Payload, error) {
	if _, err := s.requireOwnedDataModel(ctx, callerID, dataModelID); err != nil {
		return nil, err
	}
	return s.payloadStore.ListPayloadsByDataModel(ctx, strings.TrimSpace(dataModelID), includeDeleted)
}

// UpdatePayloadRequest updates an unversioned Payload's name and description.
type UpdatePayloadRequest struct {
	PayloadID   string `json:"payload_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// UpdatePayload edits an active unversioned Payload's metadata.
func (s *Service) UpdatePayload(ctx context.Context, callerID string, req UpdatePayloadRequest) (*models.Payload, error) {
	p, err := s.requireEditablePayload(ctx, callerID, req.PayloadID)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		verrs := &models.ValidationErrors{}
		verrs.Add("name", "required", "Payload name is required")
		return nil, verrs
	}
	p.Name = name
	p.Description = strings.TrimSpace(req.Description)
	p.UpdatedAt = s.nowFn().UTC()
	if err := s.payloadStore.UpdatePayload(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// VersionPayload performs a one-way, irreversible, idempotent publication of a Payload.
func (s *Service) VersionPayload(ctx context.Context, callerID, payloadID string) (*models.Payload, error) {
	var out *models.Payload
	err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		p, err := s.GetPayload(txCtx, callerID, payloadID)
		if err != nil {
			return err
		}
		if p.Status != models.StatusActive {
			return fmt.Errorf("cannot version deleted Payload: %w", models.ErrConflict)
		}
		if p.Versioned {
			out = p
			return nil
		}
		nextVer, err := s.payloadStore.NextPayloadVersion(txCtx, p.DataModelID)
		if err != nil {
			return err
		}
		now := s.nowFn().UTC()
		if err := s.payloadStore.VersionPayload(txCtx, p.ID, nextVer, now, now); err != nil {
			return err
		}
		p.Versioned = true
		p.Version = &nextVer
		p.FrozenAt = &now
		p.UpdatedAt = now
		out = p
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ClonePayloadRequest defines inputs for cloning an existing Payload (including historical versions).
type ClonePayloadRequest struct {
	SourcePayloadID string `json:"source_payload_id"`
	Name            string `json:"name"`
	Description     string `json:"description"`
}

// ClonePayload creates a new unversioned Payload preserving field identities, configs, and transition mandates.
func (s *Service) ClonePayload(ctx context.Context, callerID string, req ClonePayloadRequest) (*models.Payload, error) {
	var cloned *models.Payload
	err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		src, err := s.GetPayload(txCtx, callerID, req.SourcePayloadID)
		if err != nil {
			return err
		}
		if src.Status != models.StatusActive {
			return fmt.Errorf("cannot clone deleted Payload: %w", models.ErrConflict)
		}
		if _, err := s.requireOwnedActiveDataModel(txCtx, callerID, src.DataModelID); err != nil {
			return err
		}

		name := strings.TrimSpace(req.Name)
		if name == "" {
			name = src.Name + " (Clone)"
		}
		desc := strings.TrimSpace(req.Description)
		if desc == "" {
			desc = src.Description
		}

		now := s.nowFn().UTC()
		srcID := src.ID
		newPayload := &models.Payload{
			ID:              uuid.NewString(),
			DataModelID:     src.DataModelID,
			Name:            name,
			Description:     desc,
			Versioned:       false,
			SourcePayloadID: &srcID,
			Status:          models.StatusActive,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if err := s.payloadStore.CreatePayload(txCtx, newPayload); err != nil {
			return err
		}

		fieldIDMap := make(map[string]string, len(src.Fields))
		newFields := make([]models.Field, 0, len(src.Fields))
		for _, sf := range src.Fields {
			nf := sf
			nf.ID = uuid.NewString()
			nf.StableID = sf.EffectiveStableID()
			nf.PayloadID = newPayload.ID
			nf.CreatedAt = now
			nf.UpdatedAt = now
			if err := s.payloadStore.CreateField(txCtx, &nf); err != nil {
				return err
			}
			fieldIDMap[sf.ID] = nf.ID
			newFields = append(newFields, nf)
		}
		newPayload.Fields = newFields

		newMandates := make([]models.TransitionMandate, 0, len(src.TransitionMandates))
		for _, sm := range src.TransitionMandates {
			targetID, ok := fieldIDMap[sm.TargetFieldID]
			if !ok {
				continue
			}
			nm := sm
			nm.ID = uuid.NewString()
			nm.PayloadID = newPayload.ID
			nm.TargetFieldID = targetID
			nm.CreatedAt = now
			nm.UpdatedAt = now
			if err := s.payloadStore.CreateTransitionMandate(txCtx, &nm); err != nil {
				return err
			}
			newMandates = append(newMandates, nm)
		}
		newPayload.TransitionMandates = newMandates
		cloned = newPayload
		return nil
	})
	if err != nil {
		return nil, err
	}
	return cloned, nil
}

// SoftDeletePayload soft-deletes an unused, unversioned Payload.
func (s *Service) SoftDeletePayload(ctx context.Context, callerID, payloadID string) error {
	p, err := s.GetPayload(ctx, callerID, payloadID)
	if err != nil {
		return err
	}
	if p.Status != models.StatusActive {
		return fmt.Errorf("Payload is already deleted: %w", models.ErrConflict)
	}
	if p.Versioned {
		return fmt.Errorf("versioned Payloads cannot be independently deleted: %w", models.ErrConflict)
	}
	dm, err := s.requireOwnedDataModel(ctx, callerID, p.DataModelID)
	if err != nil {
		return err
	}
	cfg := dm.PayloadConfig
	if (cfg.ConfiguredPayloadVersion != nil && *cfg.ConfiguredPayloadVersion == p.ID) ||
		(cfg.UnconfiguredPayloadVersion != nil && *cfg.UnconfiguredPayloadVersion == p.ID) ||
		(cfg.ReadPayloadVersion != nil && *cfg.ReadPayloadVersion == p.ID) {
		return fmt.Errorf("cannot delete Payload referenced by DataModel payload_config: %w", models.ErrConflict)
	}
	now := s.nowFn().UTC()
	return s.payloadStore.SoftDeletePayload(ctx, p.ID, now, now)
}

// FieldInputRequest defines inputs for adding or updating a Payload field.
type FieldInputRequest struct {
	PayloadID                string                 `json:"payload_id"`
	FieldID                  string                 `json:"field_id,omitempty"`
	Name                     string                 `json:"name"`
	Description              string                 `json:"description"`
	FieldType                models.FieldType       `json:"field_type"`
	Required                 bool                   `json:"required"`
	IsUnique                 bool                   `json:"unique"`
	CanBeEditedAfterCreation *bool                  `json:"can_be_edited_after_creation,omitempty"`
	DefaultValue             any                    `json:"default_value,omitempty"`
	TypeConfig               models.FieldTypeConfig `json:"type_config,omitempty"`
	DisplayOrder             int                    `json:"display_order"`
}

// AddField adds a new field with a stable identity to an unversioned Payload.
func (s *Service) AddField(ctx context.Context, callerID string, req FieldInputRequest) (*models.Field, error) {
	p, err := s.requireEditablePayload(ctx, callerID, req.PayloadID)
	if err != nil {
		return nil, err
	}
	editable := true
	if req.CanBeEditedAfterCreation != nil {
		editable = *req.CanBeEditedAfterCreation
	}

	now := s.nowFn().UTC()
	id := uuid.NewString()
	f := &models.Field{
		ID:                       id,
		StableID:                 id,
		PayloadID:                p.ID,
		Name:                     strings.TrimSpace(req.Name),
		Description:              strings.TrimSpace(req.Description),
		FieldType:                req.FieldType,
		Required:                 req.Required,
		IsUnique:                 req.IsUnique,
		CanBeEditedAfterCreation: editable,
		DefaultValue:             req.DefaultValue,
		TypeConfig:               req.TypeConfig,
		DisplayOrder:             req.DisplayOrder,
		Status:                   models.StatusActive,
		CreatedAt:                now,
		UpdatedAt:                now,
	}
	if err := validateFieldDefinition(f); err != nil {
		return nil, err
	}
	if err := s.payloadStore.CreateField(ctx, f); err != nil {
		return nil, err
	}
	return f, nil
}

// UpdateField updates, renames, or reorders an existing field while preserving its stable identity.
func (s *Service) UpdateField(ctx context.Context, callerID string, req FieldInputRequest) (*models.Field, error) {
	f, err := s.payloadStore.FindFieldByID(ctx, strings.TrimSpace(req.FieldID))
	if err != nil {
		return nil, err
	}
	if f.Status != models.StatusActive {
		return nil, fmt.Errorf("cannot update deleted field: %w", models.ErrConflict)
	}
	if _, err := s.requireEditablePayload(ctx, callerID, f.PayloadID); err != nil {
		return nil, err
	}

	f.Name = strings.TrimSpace(req.Name)
	f.Description = strings.TrimSpace(req.Description)
	if req.FieldType != "" {
		f.FieldType = req.FieldType
	}
	f.Required = req.Required
	f.IsUnique = req.IsUnique
	if req.CanBeEditedAfterCreation != nil {
		f.CanBeEditedAfterCreation = *req.CanBeEditedAfterCreation
	}
	f.DefaultValue = req.DefaultValue
	f.TypeConfig = req.TypeConfig
	f.DisplayOrder = req.DisplayOrder
	f.UpdatedAt = s.nowFn().UTC()

	if err := validateFieldDefinition(f); err != nil {
		return nil, err
	}
	if err := s.payloadStore.UpdateField(ctx, f); err != nil {
		return nil, err
	}
	return f, nil
}

// ReorderFields updates display_order for fields in an unversioned Payload.
func (s *Service) ReorderFields(ctx context.Context, callerID, payloadID string, fieldOrder map[string]int) error {
	p, err := s.requireEditablePayload(ctx, callerID, payloadID)
	if err != nil {
		return err
	}
	if len(fieldOrder) == 0 {
		return fmt.Errorf("field_order cannot be empty: %w", models.ErrValidation)
	}
	return s.payloadStore.ReorderFields(ctx, p.ID, fieldOrder, s.nowFn().UTC())
}

// DeleteField soft-deletes a field from an unversioned Payload.
func (s *Service) DeleteField(ctx context.Context, callerID, fieldID string) error {
	f, err := s.payloadStore.FindFieldByID(ctx, strings.TrimSpace(fieldID))
	if err != nil {
		return err
	}
	if _, err := s.requireEditablePayload(ctx, callerID, f.PayloadID); err != nil {
		return err
	}
	return s.payloadStore.SoftDeleteField(ctx, f.ID, s.nowFn().UTC())
}

// TransitionMandateRequest defines inputs for adding or updating a TransitionMandate on an unversioned Payload.
type TransitionMandateRequest struct {
	PayloadID     string         `json:"payload_id"`
	MandateID     string         `json:"mandate_id,omitempty"`
	TargetFieldID string         `json:"target_field_id"`
	Required      bool           `json:"required"`
	DefaultValue  any            `json:"default_value,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
}

// AddTransitionMandate creates a TransitionMandate referencing a field in the target Payload only.
func (s *Service) AddTransitionMandate(ctx context.Context, callerID string, req TransitionMandateRequest) (*models.TransitionMandate, error) {
	p, err := s.requireEditablePayload(ctx, callerID, req.PayloadID)
	if err != nil {
		return nil, err
	}
	targetFieldID := strings.TrimSpace(req.TargetFieldID)
	if !payloadHasField(p, targetFieldID) {
		return nil, fmt.Errorf("target_field_id %q does not belong to target Payload %s: %w", targetFieldID, p.ID, models.ErrValidation)
	}
	now := s.nowFn().UTC()
	m := &models.TransitionMandate{
		ID:            uuid.NewString(),
		PayloadID:     p.ID,
		TargetFieldID: targetFieldID,
		Required:      req.Required,
		DefaultValue:  req.DefaultValue,
		Metadata:      req.Metadata,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := s.payloadStore.CreateTransitionMandate(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}

// UpdateTransitionMandate updates a TransitionMandate on an unversioned Payload.
func (s *Service) UpdateTransitionMandate(ctx context.Context, callerID string, req TransitionMandateRequest) (*models.TransitionMandate, error) {
	m, err := s.payloadStore.FindTransitionMandateByID(ctx, strings.TrimSpace(req.MandateID))
	if err != nil {
		return nil, err
	}
	if _, err := s.requireEditablePayload(ctx, callerID, m.PayloadID); err != nil {
		return nil, err
	}
	m.Required = req.Required
	m.DefaultValue = req.DefaultValue
	m.Metadata = req.Metadata
	m.UpdatedAt = s.nowFn().UTC()
	if err := s.payloadStore.UpdateTransitionMandate(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}

// DeleteTransitionMandate removes a TransitionMandate from an unversioned Payload.
func (s *Service) DeleteTransitionMandate(ctx context.Context, callerID, mandateID string) error {
	m, err := s.payloadStore.FindTransitionMandateByID(ctx, strings.TrimSpace(mandateID))
	if err != nil {
		return err
	}
	if _, err := s.requireEditablePayload(ctx, callerID, m.PayloadID); err != nil {
		return err
	}
	return s.payloadStore.DeleteTransitionMandate(ctx, m.ID)
}

func (s *Service) requireEditablePayload(ctx context.Context, callerID, payloadID string) (*models.Payload, error) {
	p, err := s.GetPayload(ctx, callerID, payloadID)
	if err != nil {
		return nil, err
	}
	if p.Status != models.StatusActive {
		return nil, fmt.Errorf("Payload %s is deleted: %w", p.ID, models.ErrConflict)
	}
	if p.Versioned {
		return nil, fmt.Errorf("Payload %s is versioned and immutable: %w", p.ID, models.ErrConflict)
	}
	return p, nil
}

func payloadHasField(p *models.Payload, fieldID string) bool {
	for _, f := range p.Fields {
		if f.ID == fieldID {
			return true
		}
	}
	return false
}

func (s *Service) requireOwnedDataModel(ctx context.Context, callerID, dataModelID string) (*models.DataModel, error) {
	dm, err := s.dmStore.FindByID(ctx, strings.TrimSpace(dataModelID))
	if err != nil {
		return nil, err
	}
	if dm.OwnerID != callerID {
		return nil, fmt.Errorf("caller does not own DataModel %s: %w", dm.ID, models.ErrForbidden)
	}
	return dm, nil
}

func (s *Service) requireOwnedActiveDataModel(ctx context.Context, callerID, dataModelID string) (*models.DataModel, error) {
	dm, err := s.requireOwnedDataModel(ctx, callerID, dataModelID)
	if err != nil {
		return nil, err
	}
	if dm.Status != models.StatusActive {
		return nil, fmt.Errorf("DataModel %s is deleted: %w", dm.ID, models.ErrConflict)
	}
	return dm, nil
}

func validateFieldDefinition(f *models.Field) error {
	verrs := &models.ValidationErrors{}
	if f.Name == "" {
		verrs.Add("name", "required", "field name is required")
	}
	if !models.IsValidFieldType(f.FieldType) {
		verrs.Add("field_type", "invalid_type", fmt.Sprintf("unsupported field_type %q", f.FieldType))
	}
	if f.TypeConfig.MaxLength != nil && *f.TypeConfig.MaxLength <= 0 {
		verrs.Add("type_config.max_length", "invalid_config", "max_length must be positive")
	}
	if f.FieldType == models.FieldTypeSingleChoice || f.FieldType == models.FieldTypeMultipleChoice {
		if len(f.TypeConfig.Choices) == 0 {
			verrs.Add("type_config.choices", "required", "choices must be configured for choice fields")
		} else {
			seen := make(map[string]struct{}, len(f.TypeConfig.Choices))
			for _, ch := range f.TypeConfig.Choices {
				trimmed := strings.TrimSpace(ch)
				if trimmed == "" {
					verrs.Add("type_config.choices", "invalid_choice", "choice values cannot be empty")
					break
				}
				if _, dup := seen[trimmed]; dup {
					verrs.Add("type_config.choices", "duplicate_choice", fmt.Sprintf("duplicate choice %q", trimmed))
					break
				}
				seen[trimmed] = struct{}{}
			}
		}
	}
	if f.TypeConfig.MaxSizeBytes != nil && *f.TypeConfig.MaxSizeBytes <= 0 {
		verrs.Add("type_config.max_size_bytes", "invalid_config", "max_size_bytes must be positive")
	}
	if verrs.HasErrors() {
		return verrs
	}
	return nil
}
