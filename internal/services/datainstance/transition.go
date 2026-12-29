package datainstance

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"user-base/internal/models"
)

// TransitionRequest explicitly transitions or refreshes a source DataInstance into configured_payload_version.
type TransitionRequest struct {
	DataModelID          string         `json:"data_model_id"`
	SourceDataInstanceID string         `json:"source_data_instance_id"`
	UpdateData           map[string]any `json:"data,omitempty"`
}

// TransitionResult returns both source and target DataInstances when a transition occurs.
type TransitionResult struct {
	Transitioned   bool                 `json:"transitioned_occurred"`
	SourceInstance *models.DataInstance `json:"source_instance"`
	TargetInstance *models.DataInstance `json:"target_instance"`
}

// TransitionInstance explicitly transitions or refreshes a source DataInstance into the DataModel's configured_payload_version.
func (s *Service) TransitionInstance(ctx context.Context, callerID string, req TransitionRequest) (*TransitionResult, error) {
	return s.transitionInstanceInternal(ctx, callerID, req, false)
}

func (s *Service) transitionInstanceInternal(ctx context.Context, callerID string, req TransitionRequest, failIfIncomplete bool) (*TransitionResult, error) {
	dm, err := s.requireOwnedActiveDataModel(ctx, callerID, req.DataModelID)
	if err != nil {
		return nil, err
	}
	if dm.PayloadConfig.ConfiguredPayloadVersion == nil || strings.TrimSpace(*dm.PayloadConfig.ConfiguredPayloadVersion) == "" {
		return nil, fmt.Errorf("DataModel %s has no configured_payload_version: %w", dm.ID, models.ErrValidation)
	}
	targetPayloadID := strings.TrimSpace(*dm.PayloadConfig.ConfiguredPayloadVersion)

	sourceInst, err := s.instanceStore.FindInstanceByID(ctx, strings.TrimSpace(req.SourceDataInstanceID))
	if err != nil {
		return nil, err
	}
	if sourceInst.DataModelID != dm.ID || sourceInst.Status != models.StatusActive {
		return nil, fmt.Errorf("source DataInstance %s not found in active DataModel %s: %w", sourceInst.ID, dm.ID, models.ErrNotFound)
	}
	if sourceInst.PayloadID == targetPayloadID {
		return nil, fmt.Errorf("source DataInstance %s is already on configured_payload_version %s: %w", sourceInst.ID, targetPayloadID, models.ErrConflict)
	}
	if dm.PayloadConfig.UnconfiguredPayloadVersion != nil && strings.TrimSpace(*dm.PayloadConfig.UnconfiguredPayloadVersion) != "" {
		unconf := strings.TrimSpace(*dm.PayloadConfig.UnconfiguredPayloadVersion)
		if sourceInst.PayloadID != unconf {
			return nil, fmt.Errorf("source DataInstance %s PayloadID %s does not match unconfigured_payload_version %s: %w",
				sourceInst.ID, sourceInst.PayloadID, unconf, models.ErrValidation)
		}
	}

	readPayloadID := sourceInst.PayloadID
	if dm.PayloadConfig.ReadPayloadVersion != nil && strings.TrimSpace(*dm.PayloadConfig.ReadPayloadVersion) != "" {
		readPayloadID = strings.TrimSpace(*dm.PayloadConfig.ReadPayloadVersion)
	}
	readPayload, err := s.payloadStore.FindPayloadByID(ctx, readPayloadID)
	if err != nil {
		return nil, fmt.Errorf("load read payload: %w", err)
	}
	targetPayload, err := s.payloadStore.FindPayloadByID(ctx, targetPayloadID)
	if err != nil {
		return nil, fmt.Errorf("load target payload: %w", err)
	}

	readByStable := make(map[string]models.Field, len(readPayload.Fields))
	for _, rf := range readPayload.Fields {
		readByStable[rf.EffectiveStableID()] = rf
	}

	var targetInst *models.DataInstance
	var isNewTarget bool
	existingTarget, err := s.instanceStore.FindInstanceBySourceAndPayload(ctx, sourceInst.ID, targetPayload.ID)
	if err == nil && existingTarget != nil {
		targetInst = existingTarget
		isNewTarget = false
	} else if err != nil && !errors.Is(err, models.ErrNotFound) {
		return nil, err
	} else {
		isNewTarget = true
		now := s.nowFn().UTC()
		srcID := sourceInst.ID
		cfgTargetID := targetPayload.ID
		cfgSourcePayloadID := sourceInst.PayloadID
		var readVerCopy *string
		if dm.PayloadConfig.ReadPayloadVersion != nil {
			rv := strings.TrimSpace(*dm.PayloadConfig.ReadPayloadVersion)
			readVerCopy = &rv
		}
		ptsCopy := append([]models.TransitionInteractionPoint(nil), dm.PayloadConfig.AutoTransitionPoints...)
		targetInst = &models.DataInstance{
			ID:                   uuid.NewString(),
			DataModelID:          dm.ID,
			PayloadID:            targetPayload.ID,
			SourceDataInstanceID: &srcID,
			Transitioned:         false,
			PayloadConfig: &models.PayloadConfiguration{
				ConfiguredPayloadVersion:   &cfgTargetID,
				UnconfiguredPayloadVersion: &cfgSourcePayloadID,
				ReadPayloadVersion:         readVerCopy,
				AutoTransitionPoints:       ptsCopy,
			},
			Data:      make(map[string]any, len(targetPayload.Fields)),
			Status:    models.StatusActive,
			CreatedAt: now,
			UpdatedAt: now,
		}
	}

	// Copy values from source (using readPayload field identities) and apply target-only defaults on initial transition.
	for _, tf := range targetPayload.Fields {
		sid := tf.EffectiveStableID()
		if _, hasInRead := readByStable[sid]; hasInRead {
			srcVal := sourceInst.Data[sid]
			if !isEmptyValue(srcVal) {
				targetInst.Data[sid] = srcVal
			} else if isNewTarget && tf.DefaultValue != nil && !isEmptyValue(tf.DefaultValue) {
				targetInst.Data[sid] = tf.DefaultValue
			}
		} else if isNewTarget {
			// Target-only field on initial transition: apply default if present.
			if tf.DefaultValue != nil && !isEmptyValue(tf.DefaultValue) {
				targetInst.Data[sid] = tf.DefaultValue
			}
		}
	}

	// Incorporate any supplied update values (e.g. from automatic transition on Update).
	if len(req.UpdateData) > 0 {
		for _, tf := range targetPayload.Fields {
			if rawVal, provided := req.UpdateData[tf.Name]; provided {
				if isEmptyValue(rawVal) {
					targetInst.Data[tf.EffectiveStableID()] = nil
				} else {
					normVal, valErr := validateAndNormalizeValue(tf, rawVal, s.mediaProvider)
					if valErr != nil {
						verrs := &models.ValidationErrors{}
						verrs.Add(tf.Name, "invalid_value", valErr.Error())
						return nil, verrs
					}
					targetInst.Data[tf.EffectiveStableID()] = normVal
				}
			}
		}
	}

	// Process TransitionMandates using applied_mandates ledger.
	appliedList, err := s.instanceStore.ListAppliedMandatesByInstance(ctx, targetInst.ID)
	if err != nil {
		return nil, err
	}
	appliedSet := make(map[string]bool, len(appliedList))
	for _, am := range appliedList {
		appliedSet[am.TransitionMandateID] = true
	}

	fieldByID := make(map[string]models.Field, len(targetPayload.Fields))
	for _, tf := range targetPayload.Fields {
		fieldByID[tf.ID] = tf
	}

	now := s.nowFn().UTC()
	var newApplied []*models.AppliedMandate
	for _, m := range targetPayload.TransitionMandates {
		if appliedSet[m.ID] {
			continue
		}
		tf, ok := fieldByID[m.TargetFieldID]
		if ok {
			sid := tf.EffectiveStableID()
			if isEmptyValue(targetInst.Data[sid]) && m.DefaultValue != nil && !isEmptyValue(m.DefaultValue) {
				normVal, valErr := validateAndNormalizeValue(tf, m.DefaultValue, s.mediaProvider)
				if valErr == nil {
					targetInst.Data[sid] = normVal
				}
			}
		}
		newApplied = append(newApplied, &models.AppliedMandate{
			ID:                  uuid.NewString(),
			DataInstanceID:      targetInst.ID,
			TransitionMandateID: m.ID,
			AppliedAt:           now,
		})
	}

	// Evaluate target DataInstance strictly against target Payload validation rules.
	evalErrs := s.evaluateAgainstPayload(ctx, targetInst, targetPayload)
	if failIfIncomplete && evalErrs.HasErrors() {
		// Provide actionable guidance for missing required fields without defaults.
		actionable := &models.ValidationErrors{}
		for _, fe := range evalErrs.Errors {
			if fe.Code == "required" {
				actionable.Add(fe.Field, "transition_required_missing",
					fmt.Sprintf("field %q is required by the configured Payload version and has no default; supply %q in the update request body to complete transitioning", fe.Field, fe.Field))
			} else {
				actionable.Add(fe.Field, fe.Code, fe.Message)
			}
		}
		return nil, actionable
	}

	targetInst.Transitioned = !evalErrs.HasErrors()
	targetInst.UpdatedAt = now

	if err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if isNewTarget {
			if err := s.instanceStore.CreateInstance(txCtx, targetInst); err != nil {
				return err
			}
		} else {
			if err := s.instanceStore.UpdateInstance(txCtx, targetInst); err != nil {
				return err
			}
		}
		for _, am := range newApplied {
			if err := s.instanceStore.CreateAppliedMandate(txCtx, am); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	srcProj, err := s.projectInstance(ctx, callerID, sourceInst, readPayload, nil, nil, map[string]bool{sourceInst.ID: true}, 0)
	if err != nil {
		return nil, err
	}
	tgtProj, err := s.projectInstance(ctx, callerID, targetInst, targetPayload, nil, nil, map[string]bool{targetInst.ID: true}, 0)
	if err != nil {
		return nil, err
	}
	return &TransitionResult{
		Transitioned:   true,
		SourceInstance: srcProj,
		TargetInstance: tgtProj,
	}, nil
}

// EvaluateInstance performs read-only evaluation against the instance's Payload rules and updates its transitioned state.
func (s *Service) EvaluateInstance(ctx context.Context, callerID, dataModelID, instanceID string) (*models.DataInstance, *models.ValidationErrors, error) {
	dm, err := s.requireOwnedActiveDataModel(ctx, callerID, dataModelID)
	if err != nil {
		return nil, nil, err
	}
	inst, err := s.instanceStore.FindInstanceByID(ctx, strings.TrimSpace(instanceID))
	if err != nil {
		return nil, nil, err
	}
	if inst.DataModelID != dm.ID || inst.Status != models.StatusActive {
		return nil, nil, fmt.Errorf("DataInstance %s not found: %w", inst.ID, models.ErrNotFound)
	}
	p, err := s.payloadStore.FindPayloadByID(ctx, inst.PayloadID)
	if err != nil {
		return nil, nil, err
	}

	evalErrs := s.evaluateAgainstPayload(ctx, inst, p)
	nextTransitioned := !evalErrs.HasErrors()
	if !inst.Transitioned && nextTransitioned {
		inst.Transitioned = true
		inst.UpdatedAt = s.nowFn().UTC()
		if err := s.instanceStore.UpdateInstance(ctx, inst); err != nil {
			return nil, nil, err
		}
	}
	proj, err := s.projectInstance(ctx, callerID, inst, p, nil, nil, map[string]bool{inst.ID: true}, 0)
	if err != nil {
		return nil, nil, err
	}
	if evalErrs.HasErrors() {
		return proj, evalErrs, nil
	}
	return proj, nil, nil
}

func (s *Service) evaluateAgainstPayload(ctx context.Context, inst *models.DataInstance, p *models.Payload) *models.ValidationErrors {
	verrs := &models.ValidationErrors{}
	for _, f := range p.Fields {
		val := inst.Data[f.EffectiveStableID()]
		if isEmptyValue(val) {
			if f.Required {
				verrs.Add(f.Name, "required", fmt.Sprintf("field %q is required", f.Name))
			}
			continue
		}
		normVal, valErr := validateAndNormalizeValue(f, val, s.mediaProvider)
		if valErr != nil {
			verrs.Add(f.Name, "invalid_value", valErr.Error())
			continue
		}
		if f.FieldType == models.FieldTypeReference {
			ref, _ := parseDataReference(normVal)
			if refErr := s.verifyReferenceTarget(ctx, ref); refErr != nil {
				verrs.Add(f.Name, "invalid_reference", refErr.Error())
			}
		}
	}
	return verrs
}
