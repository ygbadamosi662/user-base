package models

import "time"

// FieldType identifies the supported UserBase field types.
type FieldType string

const (
	FieldTypeShortText      FieldType = "short_text"
	FieldTypeLongText       FieldType = "long_text"
	FieldTypeNumber         FieldType = "number"
	FieldTypeMoney          FieldType = "money"
	FieldTypeYesNo          FieldType = "yes_no"
	FieldTypeDate           FieldType = "date"
	FieldTypeDateTime       FieldType = "date_time"
	FieldTypeSingleChoice   FieldType = "single_choice"
	FieldTypeMultipleChoice FieldType = "multiple_choice"
	FieldTypeReference      FieldType = "reference"
	FieldTypeMedia          FieldType = "media"
)

// IsValidFieldType reports whether ft is a supported UserBase field type.
func IsValidFieldType(ft FieldType) bool {
	switch ft {
	case FieldTypeShortText,
		FieldTypeLongText,
		FieldTypeNumber,
		FieldTypeMoney,
		FieldTypeYesNo,
		FieldTypeDate,
		FieldTypeDateTime,
		FieldTypeSingleChoice,
		FieldTypeMultipleChoice,
		FieldTypeReference,
		FieldTypeMedia:
		return true
	default:
		return false
	}
}

// FieldTypeConfig holds type-specific configuration for a Payload field.
type FieldTypeConfig struct {
	MaxLength          *int     `json:"max_length,omitempty"`
	Choices            []string `json:"choices,omitempty"`
	AcceptedCategories []string `json:"accepted_categories,omitempty"`
	AcceptedMimeTypes  []string `json:"accepted_mime_types,omitempty"`
	MaxSizeBytes       *int64   `json:"max_size_bytes,omitempty"`
}

// Payload defines the structure of DataInstances belonging to a DataModel.
type Payload struct {
	ID                string              `json:"id"`
	DataModelID       string              `json:"data_model_id"`
	Name              string              `json:"name"`
	Description       string              `json:"description"`
	Versioned         bool                `json:"versioned"`
	Version           *int                `json:"version,omitempty"`
	SourcePayloadID   *string             `json:"source_payload_id,omitempty"`
	FrozenAt          *time.Time          `json:"frozen_at,omitempty"`
	Fields            []Field             `json:"fields"`
	TransitionMandates []TransitionMandate `json:"transition_mandates,omitempty"`
	Status            LifecycleStatus     `json:"status"`
	DeletedAt         *time.Time          `json:"deleted_at,omitempty"`
	CreatedAt         time.Time           `json:"created_at"`
	UpdatedAt         time.Time           `json:"updated_at"`
}

// Field defines a single structured attribute within a Payload with a stable identity.
type Field struct {
	ID                       string          `json:"id"`
	StableID                 string          `json:"stable_id"`
	PayloadID                string          `json:"payload_id"`
	Name                     string          `json:"name"`
	Description              string          `json:"description"`
	FieldType                FieldType       `json:"field_type"`
	Required                 bool            `json:"required"`
	IsUnique                 bool            `json:"unique"`
	CanBeEditedAfterCreation bool            `json:"can_be_edited_after_creation"`
	DefaultValue             any             `json:"default_value,omitempty"`
	TypeConfig               FieldTypeConfig `json:"type_config,omitempty"`
	DisplayOrder             int             `json:"display_order"`
	Status                   LifecycleStatus `json:"status"`
	CreatedAt                time.Time       `json:"created_at"`
	UpdatedAt                time.Time       `json:"updated_at"`
}

// EffectiveStableID returns the stable logical field identity preserved across Payload clones.
func (f Field) EffectiveStableID() string {
	if f.StableID != "" {
		return f.StableID
	}
	return f.ID
}

// TransitionMandate defines a default patch for a target Payload field during automatic transitioning.
type TransitionMandate struct {
	ID            string         `json:"id"`
	PayloadID     string         `json:"payload_id"`
	TargetFieldID string         `json:"target_field_id"`
	Required      bool           `json:"required"`
	DefaultValue  any            `json:"default_value,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}
