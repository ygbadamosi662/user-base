package models

import (
	"fmt"
	"time"
)

// DataInstance represents a stored structured record belonging to a DataModel and Payload.
// Data is persisted keyed by stable field_id and resolved to field names on retrieval.
type DataInstance struct {
	ID                   string          `json:"id"`
	DataModelID          string          `json:"data_model_id"`
	PayloadID            string          `json:"payload_id"`
	SourceDataInstanceID *string               `json:"source_data_instance_id,omitempty"`
	Transitioned         bool                  `json:"transitioned"`
	BehindConfigured     bool                  `json:"behind_configured_version,omitempty"`
	PayloadConfig        *PayloadConfiguration `json:"payload_config,omitempty"`
	Data                 map[string]any        `json:"data"`
	Status               LifecycleStatus `json:"status"`
	DeletedAt            *time.Time      `json:"deleted_at,omitempty"`
	CreatedAt            time.Time       `json:"created_at"`
	UpdatedAt            time.Time       `json:"updated_at"`
}

// AppliedMandate records that a transition mandate has been processed for a target DataInstance.
type AppliedMandate struct {
	ID                  string    `json:"id"`
	DataInstanceID      string    `json:"data_instance_id"`
	TransitionMandateID string    `json:"transition_mandate_id"`
	AppliedAt           time.Time `json:"applied_at"`
}

// DataReference represents a typed reference to another DataInstance.
type DataReference struct {
	DataModelID    string `json:"data_model_id"`
	DataInstanceID string `json:"data_instance_id"`
}

// DeletedReferenceMarker returns the canonical representation of a soft-deleted reference target.
func DeletedReferenceMarker(dataModelID, deletedInstanceID string) string {
	return fmt.Sprintf("deleted-instance(%s, %s)", dataModelID, deletedInstanceID)
}

// MediaReference stores external media metadata without storing file bytes in UserBase.
type MediaReference struct {
	StorageProvider  string `json:"storage_provider"`
	Bucket           string `json:"bucket"`
	ObjectKey        string `json:"object_key"`
	Category         string `json:"category"`
	ContentType      string `json:"content_type"`
	SizeBytes        int64  `json:"size_bytes"`
	OriginalFilename string `json:"original_filename,omitempty"`
	DownloadURL      string `json:"download_url,omitempty"`
}

// UniqueValueReservation enforces uniqueness across active and soft-deleted DataInstances.
type UniqueValueReservation struct {
	ID              string    `json:"id"`
	DataModelID     string    `json:"data_model_id"`
	FieldID         string    `json:"field_id"`
	DataInstanceID  string    `json:"data_instance_id"`
	NormalizedValue string    `json:"normalized_value"`
	CreatedAt       time.Time `json:"created_at"`
}

// FilterOperator defines supported collection filtering operators.
type FilterOperator string

const (
	FilterOpEq  FilterOperator = "eq"
	FilterOpNeq FilterOperator = "neq"
	FilterOpIn  FilterOperator = "in"
	FilterOpGt  FilterOperator = "gt"
	FilterOpGte FilterOperator = "gte"
	FilterOpLt  FilterOperator = "lt"
	FilterOpLte FilterOperator = "lte"
)

// QueryFilter represents a single field or nested reference-path filter predicate.
type QueryFilter struct {
	FieldPath string         `json:"field_path"`
	Operator  FilterOperator `json:"operator"`
	Value     any            `json:"value"`
}

// SortDirection defines ascending or descending sort order.
type SortDirection string

const (
	SortAsc  SortDirection = "asc"
	SortDesc SortDirection = "desc"
)

// SortSpec defines sorting on a field or nested path.
type SortSpec struct {
	FieldPath string        `json:"field_path"`
	Direction SortDirection `json:"direction"`
}

// PaginationSpec defines bounded public pagination parameters.
type PaginationSpec struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// ExpandNode specifies requested field selection and nested reference expansions.
type ExpandNode struct {
	Fields []string               `json:"fields,omitempty"`
	Expand map[string]*ExpandNode `json:"expand,omitempty"`
}

// QueryDataInstancesRequest defines parameters for generic DataInstance collection retrieval.
type QueryDataInstancesRequest struct {
	DataModelID  string                 `json:"data_model_id"`
	PayloadID    string                 `json:"payload_id,omitempty"`
	VersionAware bool                   `json:"version_aware,omitempty"`
	Filters      []QueryFilter          `json:"filters,omitempty"`
	Sort         []SortSpec             `json:"sort,omitempty"`
	Pagination   PaginationSpec         `json:"pagination,omitempty"`
	Fields       []string               `json:"fields,omitempty"`
	Expand       map[string]*ExpandNode `json:"expand,omitempty"`
}

// QueryDataInstancesResult returns paginated DataInstances and total count.
type QueryDataInstancesResult struct {
	Items  []*DataInstance `json:"items"`
	Total  int             `json:"total"`
	Limit  int             `json:"limit"`
	Offset int             `json:"offset"`
}
