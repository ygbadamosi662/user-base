package models

import "time"

// TransitionInteractionPoint identifies an interaction point that can trigger automatic transitioning.
type TransitionInteractionPoint string

const (
	InteractionUpdate        TransitionInteractionPoint = "update"
	InteractionGet           TransitionInteractionPoint = "get"
	InteractionQuery         TransitionInteractionPoint = "query"
	InteractionReferenceRead TransitionInteractionPoint = "reference_read"
)

// PayloadConfiguration configures active, unconfigured, and read Payload versions on a DataModel.
type PayloadConfiguration struct {
	ConfiguredPayloadVersion   *string                      `json:"configured_payload_version,omitempty"`
	UnconfiguredPayloadVersion *string                      `json:"unconfigured_payload_version,omitempty"`
	ReadPayloadVersion         *string                      `json:"read_payload_version,omitempty"`
	AutoTransitionPoints       []TransitionInteractionPoint `json:"auto_transition_points,omitempty"`
}

// HasAutoTransitionPoint reports whether pt is enabled for automatic transitioning.
func (c PayloadConfiguration) HasAutoTransitionPoint(pt TransitionInteractionPoint) bool {
	for _, p := range c.AutoTransitionPoints {
		if p == pt {
			return true
		}
	}
	return false
}

// DataModel represents a user's independently managed data collection.
type DataModel struct {
	ID            string               `json:"id"`
	OwnerID       string               `json:"owner_id"`
	Name          string               `json:"name"`
	Description   string               `json:"description"`
	PayloadConfig PayloadConfiguration `json:"payload_config,omitempty"`
	Status        LifecycleStatus      `json:"status"`
	DeletedAt     *time.Time           `json:"deleted_at,omitempty"`
	CreatedAt     time.Time            `json:"created_at"`
	UpdatedAt     time.Time            `json:"updated_at"`
}

// OwnershipTransferStatus tracks the lifecycle of a DataModel ownership transfer.
type OwnershipTransferStatus string

const (
	TransferPending   OwnershipTransferStatus = "pending"
	TransferAccepted  OwnershipTransferStatus = "accepted"
	TransferRejected  OwnershipTransferStatus = "rejected"
	TransferCancelled OwnershipTransferStatus = "cancelled"
	TransferExpired   OwnershipTransferStatus = "expired"
)

// OwnershipTransfer represents a proposed transfer of DataModel ownership.
type OwnershipTransfer struct {
	ID          string                  `json:"id"`
	DataModelID string                  `json:"data_model_id"`
	FromOwnerID string                  `json:"from_owner_id"`
	ToOwnerID   string                  `json:"to_owner_id"`
	Status      OwnershipTransferStatus `json:"status"`
	ExpiresAt   time.Time               `json:"expires_at"`
	ResolvedAt  *time.Time              `json:"resolved_at,omitempty"`
	CreatedAt   time.Time               `json:"created_at"`
	UpdatedAt   time.Time               `json:"updated_at"`
}

// OwnershipHistory records immutable ownership periods for provenance.
type OwnershipHistory struct {
	ID              string     `json:"id"`
	DataModelID     string     `json:"data_model_id"`
	OwnerID         string     `json:"owner_id"`
	PreviousOwnerID *string    `json:"previous_owner_id,omitempty"`
	TransferID      *string    `json:"transfer_id,omitempty"`
	StartedAt       time.Time  `json:"started_at"`
	EndedAt         *time.Time `json:"ended_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

// ConfirmationOperation identifies high-impact operations requiring two-step confirmation.
type ConfirmationOperation string

const (
	ConfirmOpDeleteDataModel  ConfirmationOperation = "delete_data_model"
	ConfirmOpRestoreDataModel ConfirmationOperation = "restore_data_model"
)

// ConfirmationChallenge stores a one-time confirmation token for high-impact operations.
type ConfirmationChallenge struct {
	ID             string                `json:"id"`
	MerchantID     string                `json:"merchant_id"`
	DataModelID    string                `json:"data_model_id"`
	Operation      ConfirmationOperation `json:"operation"`
	TokenHash      string                `json:"-"`
	WarningMessage string                `json:"warning_message"`
	ExpiresAt      time.Time             `json:"expires_at"`
	ConsumedAt     *time.Time            `json:"consumed_at,omitempty"`
	CreatedAt      time.Time             `json:"created_at"`
}

// AuditEvent records an immutable audit trail entry for sensitive lifecycle actions.
type AuditEvent struct {
	ID         string         `json:"id"`
	ActorID    string         `json:"actor_id"`
	EntityType string         `json:"entity_type"`
	EntityID   string         `json:"entity_id"`
	Action     string         `json:"action"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
}
