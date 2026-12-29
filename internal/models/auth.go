package models

import "time"

// MerchantStatus represents the onboarding/account status of a merchant.
type MerchantStatus string

const (
	MerchantStatusPendingEnrollment MerchantStatus = "pending_enrollment"
	MerchantStatusActive            MerchantStatus = "active"
	MerchantStatusSuspended         MerchantStatus = "suspended"
)

// Merchant represents an independent UserBase account and DataModel owner.
type Merchant struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Email     string         `json:"email"`
	Status    MerchantStatus `json:"status"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// MerchantTOTPCredential stores the encrypted TOTP secret and replay-protection state.
type MerchantTOTPCredential struct {
	MerchantID      string     `json:"merchant_id"`
	EncryptedSecret []byte     `json:"-"`
	Nonce           []byte     `json:"-"`
	Enrolled        bool       `json:"enrolled"`
	LastUsedStep    int64      `json:"-"`
	FailedAttempts  int        `json:"-"`
	LockedUntil     *time.Time `json:"-"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// MerchantRecoveryCode stores a hashed one-time recovery code for lost authenticator access.
type MerchantRecoveryCode struct {
	ID         string     `json:"id"`
	MerchantID string     `json:"merchant_id"`
	CodeHash   string     `json:"-"`
	UsedAt     *time.Time `json:"used_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// AuthToken represents an API access token stored strictly as a SHA-256 hash.
type AuthToken struct {
	ID         string     `json:"id"`
	MerchantID string     `json:"merchant_id"`
	TokenHash  string     `json:"-"`
	Label      string     `json:"label"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}
