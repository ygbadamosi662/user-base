package datainstance

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"

	"user-base/internal/models"
	"user-base/internal/services/media"
)

// isEmptyValue implements UserBase's explicit, type-aware emptiness definition.
// Integer 0 and boolean false are valid populated values (never empty).
func isEmptyValue(val any) bool {
	if val == nil {
		return true
	}
	switch v := val.(type) {
	case string:
		return strings.TrimSpace(v) == ""
	case []any:
		return len(v) == 0
	case []string:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	default:
		return false
	}
}

// validateAndNormalizeValue validates a non-empty value against the field definition
// and returns the canonical storable representation (preserving original text casing/spacing).
func validateAndNormalizeValue(f models.Field, raw any, mediaProvider media.MediaStorageProvider) (any, error) {
	switch f.FieldType {
	case models.FieldTypeShortText, models.FieldTypeLongText:
		s, ok := raw.(string)
		if !ok {
			return nil, fmt.Errorf("expected text string")
		}
		if f.TypeConfig.MaxLength != nil && utf8.RuneCountInString(s) > *f.TypeConfig.MaxLength {
			return nil, fmt.Errorf("exceeds maximum length of %d characters", *f.TypeConfig.MaxLength)
		}
		return s, nil

	case models.FieldTypeNumber:
		return parseStrictInt64(raw)

	case models.FieldTypeMoney:
		d, err := parseStrictDecimal(raw)
		if err != nil {
			return nil, err
		}
		return d.String(), nil

	case models.FieldTypeYesNo:
		b, ok := raw.(bool)
		if !ok {
			return nil, fmt.Errorf("expected boolean (true or false)")
		}
		return b, nil

	case models.FieldTypeDate:
		s, ok := raw.(string)
		if !ok {
			return nil, fmt.Errorf("expected date string in YYYY-MM-DD format")
		}
		t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
		if err != nil {
			return nil, fmt.Errorf("invalid date format, expected YYYY-MM-DD")
		}
		return t.Format("2006-01-02"), nil

	case models.FieldTypeDateTime:
		s, ok := raw.(string)
		if !ok {
			return nil, fmt.Errorf("expected RFC3339 date-time string with explicit timezone")
		}
		t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(s))
		if err != nil {
			return nil, fmt.Errorf("invalid date_time format, expected RFC3339 with explicit timezone")
		}
		return t.UTC().Format(time.RFC3339Nano), nil

	case models.FieldTypeSingleChoice:
		s, ok := raw.(string)
		if !ok {
			return nil, fmt.Errorf("expected single choice string")
		}
		if !choiceAllowed(f.TypeConfig.Choices, s) {
			return nil, fmt.Errorf("choice %q is not in configured choices", s)
		}
		return s, nil

	case models.FieldTypeMultipleChoice:
		items, err := parseStringSlice(raw)
		if err != nil {
			return nil, err
		}
		seen := make(map[string]struct{}, len(items))
		for _, item := range items {
			if !choiceAllowed(f.TypeConfig.Choices, item) {
				return nil, fmt.Errorf("choice %q is not in configured choices", item)
			}
			if _, dup := seen[item]; dup {
				return nil, fmt.Errorf("duplicate choice %q is not allowed", item)
			}
			seen[item] = struct{}{}
		}
		return items, nil

	case models.FieldTypeReference:
		ref, err := parseDataReference(raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"data_model_id":    ref.DataModelID,
			"data_instance_id": ref.DataInstanceID,
		}, nil

	case models.FieldTypeMedia:
		mref, err := parseMediaReference(raw)
		if err != nil {
			return nil, err
		}
		if mediaProvider != nil {
			if err := mediaProvider.ValidateReference(mref, f.TypeConfig); err != nil {
				return nil, err
			}
		}
		return mref, nil

	default:
		return nil, fmt.Errorf("unsupported field type %q", f.FieldType)
	}
}

func normalizeUniqueValue(f models.Field, val any) string {
	switch f.FieldType {
	case models.FieldTypeShortText, models.FieldTypeLongText, models.FieldTypeSingleChoice:
		s, _ := val.(string)
		return strings.ToLower(strings.TrimSpace(s))
	default:
		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprintf("%v", val)
		}
		return string(b)
	}
}

func parseStrictInt64(raw any) (int64, error) {
	switch v := raw.(type) {
	case int:
		return int64(v), nil
	case int64:
		return v, nil
	case int32:
		return int64(v), nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) != v {
			return 0, fmt.Errorf("expected integer, decimal values are not allowed")
		}
		return int64(v), nil
	case json.Number:
		s := v.String()
		if strings.ContainsAny(s, ".eE") {
			return 0, fmt.Errorf("expected integer, decimal values are not allowed")
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid integer value")
		}
		return n, nil
	default:
		return 0, fmt.Errorf("expected integer number")
	}
}

func parseStrictDecimal(raw any) (decimal.Decimal, error) {
	switch v := raw.(type) {
	case decimal.Decimal:
		return v, nil
	case string:
		d, err := decimal.NewFromString(strings.TrimSpace(v))
		if err != nil {
			return decimal.Zero, fmt.Errorf("invalid money decimal value")
		}
		return d, nil
	case int:
		return decimal.NewFromInt(int64(v)), nil
	case int64:
		return decimal.NewFromInt(v), nil
	case float64:
		return decimal.NewFromFloat(v), nil
	case json.Number:
		d, err := decimal.NewFromString(v.String())
		if err != nil {
			return decimal.Zero, fmt.Errorf("invalid money decimal value")
		}
		return d, nil
	default:
		return decimal.Zero, fmt.Errorf("expected money decimal value")
	}
}

func parseStringSlice(raw any) ([]string, error) {
	switch v := raw.(type) {
	case []string:
		return v, nil
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("expected array of choice strings")
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("expected array of choice strings")
	}
}

func parseDataReference(raw any) (models.DataReference, error) {
	switch v := raw.(type) {
	case models.DataReference:
		if strings.TrimSpace(v.DataModelID) == "" || strings.TrimSpace(v.DataInstanceID) == "" {
			return models.DataReference{}, fmt.Errorf("reference requires non-empty data_model_id and data_instance_id")
		}
		return models.DataReference{
			DataModelID:    strings.TrimSpace(v.DataModelID),
			DataInstanceID: strings.TrimSpace(v.DataInstanceID),
		}, nil
	case map[string]any:
		dmID, _ := v["data_model_id"].(string)
		instID, _ := v["data_instance_id"].(string)
		dmID = strings.TrimSpace(dmID)
		instID = strings.TrimSpace(instID)
		if dmID == "" || instID == "" {
			return models.DataReference{}, fmt.Errorf("reference requires non-empty data_model_id and data_instance_id")
		}
		return models.DataReference{DataModelID: dmID, DataInstanceID: instID}, nil
	default:
		return models.DataReference{}, fmt.Errorf("expected reference object {data_model_id, data_instance_id}")
	}
}

func parseMediaReference(raw any) (models.MediaReference, error) {
	b, err := json.Marshal(raw)
	if err != nil {
		return models.MediaReference{}, fmt.Errorf("invalid media reference object")
	}
	var ref models.MediaReference
	if err := json.Unmarshal(b, &ref); err != nil {
		return models.MediaReference{}, fmt.Errorf("invalid media reference object")
	}
	return ref, nil
}

func choiceAllowed(choices []string, val string) bool {
	for _, c := range choices {
		if c == val {
			return true
		}
	}
	return false
}
