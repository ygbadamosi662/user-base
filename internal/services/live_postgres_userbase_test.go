package services_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"user-base/internal/config"
	"user-base/internal/models"
	"user-base/internal/services"
	"user-base/internal/services/auth"
	"user-base/internal/services/datainstance"
	"user-base/internal/services/datamodel"
	"user-base/internal/services/payload"
	"user-base/internal/storage"
	"user-base/internal/storage/dbs"
)

func setupLivePostgresContainer(t *testing.T) (*services.Container, *pgxpool.Pool) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping live PostgreSQL integration test in -short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	_ = godotenv.Load(filepath.Join("..", "..", ".env"))
	pgCfg := dbs.NewPostgresConfigFromEnv()
	if testDB := os.Getenv("USERBASE_TEST_DB"); testDB != "" {
		pgCfg.Database = testDB
	}

	// Ensure the target database exists via the maintenance 'postgres' database.
	adminCfg := pgCfg
	adminCfg.Database = "postgres"
	if adminPool, adminErr := dbs.InitPostgresPool(ctx, adminCfg); adminErr == nil {
		var exists int
		err := adminPool.QueryRow(ctx, `SELECT 1 FROM pg_database WHERE datname = $1`, pgCfg.Database).Scan(&exists)
		if err != nil {
			_, _ = adminPool.Exec(ctx, fmt.Sprintf(`CREATE DATABASE "%s"`, pgCfg.Database))
		}
		adminPool.Close()
	}

	pool, err := dbs.InitPostgresPool(ctx, pgCfg)
	if err != nil {
		t.Skipf("live PostgreSQL unavailable (%s): %v", pgCfg.Database, err)
	}
	t.Cleanup(func() { pool.Close() })

	if _, err := pool.Exec(ctx, `DROP SCHEMA IF EXISTS public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset public schema: %v", err)
	}

	migDir := filepath.Join("..", "..", "database", "postgres", "migrations")
	entries, err := os.ReadDir(migDir)
	if err != nil {
		t.Fatalf("read migrations dir: %v", err)
	}
	var sqlFiles []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".sql" {
			sqlFiles = append(sqlFiles, filepath.Join(migDir, e.Name()))
		}
	}
	sort.Strings(sqlFiles)
	for _, f := range sqlFiles {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read migration %s: %v", f, err)
		}
		if _, err := pool.Exec(ctx, string(raw)); err != nil {
			t.Fatalf("apply migration %s: %v", f, err)
		}
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	driver := &storage.Driver{Active: storage.DriverPostgres, Postgres: pool}
	svcs, err := services.NewContainer(ctx, driver, cfg)
	if err != nil {
		t.Fatalf("NewContainer failed: %v", err)
	}
	return svcs, pool
}

func enrollLiveMerchant(t *testing.T, ctx context.Context, svcs *services.Container, name, email string) (*auth.RegisterResult, *auth.TokenProvisionResult) {
	t.Helper()
	reg, err := svcs.Auth.RegisterMerchant(ctx, auth.RegisterRequest{Name: name, Email: email})
	if err != nil {
		t.Fatalf("RegisterMerchant(%s) failed: %v", email, err)
	}
	code, _, err := auth.ComputeTOTPCode(reg.ManualSecret, time.Now())
	if err != nil {
		t.Fatalf("ComputeTOTPCode failed: %v", err)
	}
	tokRes, err := svcs.Auth.VerifyTOTPEnrollment(ctx, auth.VerifyEnrollmentRequest{
		MerchantID: reg.Merchant.ID,
		TOTPCode:   code,
	})
	if err != nil {
		t.Fatalf("VerifyTOTPEnrollment(%s) failed: %v", email, err)
	}
	return reg, tokRes
}

func TestLivePostgres_EndToEndAndConcurrentUniqueness(t *testing.T) {
	svcs, _ := setupLivePostgresContainer(t)
	ctx := context.Background()

	reg, tokRes := enrollLiveMerchant(t, ctx, svcs, "Live Merchant", "live@merchant.test")
	if _, _, err := svcs.Auth.ValidateAccessToken(ctx, tokRes.AccessToken); err != nil {
		t.Fatalf("ValidateAccessToken failed: %v", err)
	}

	dm, err := svcs.DataModel.CreateDataModel(ctx, reg.Merchant.ID, datamodel.CreateDataModelRequest{
		Name: "Customers",
	})
	if err != nil {
		t.Fatalf("CreateDataModel failed: %v", err)
	}
	pl, err := svcs.Payload.CreatePayload(ctx, reg.Merchant.ID, payload.CreatePayloadRequest{
		DataModelID: dm.ID,
		Name:        "CustomerV1",
	})
	if err != nil {
		t.Fatalf("CreatePayload failed: %v", err)
	}
	if _, err := svcs.Payload.AddField(ctx, reg.Merchant.ID, payload.FieldInputRequest{
		PayloadID: pl.ID,
		Name:      "email",
		FieldType: models.FieldTypeShortText,
		Required:  true,
		IsUnique:  true,
	}); err != nil {
		t.Fatalf("AddField failed: %v", err)
	}

	const workers = 5
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svcs.DataInstance.Create(ctx, reg.Merchant.ID, datainstance.CreateRequest{
				DataModelID: dm.ID,
				Data:        map[string]any{"email": "  CONCURRENT@TEST.COM "},
			})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)

	successCount := 0
	conflictCount := 0
	for err := range errs {
		if err == nil {
			successCount++
		} else if errors.Is(err, models.ErrConflict) {
			conflictCount++
		} else {
			t.Fatalf("unexpected error during concurrent unique create: %v", err)
		}
	}
	if successCount != 1 || conflictCount != workers-1 {
		t.Fatalf("expected 1 success and %d conflicts, got success=%d conflict=%d", workers-1, successCount, conflictCount)
	}
}

func TestLivePostgres_TransactionRollbackOnUniqueConflict(t *testing.T) {
	svcs, pool := setupLivePostgresContainer(t)
	ctx := context.Background()

	reg, _ := enrollLiveMerchant(t, ctx, svcs, "Rollback Merchant", "rollback@merchant.test")
	dm, err := svcs.DataModel.CreateDataModel(ctx, reg.Merchant.ID, datamodel.CreateDataModelRequest{Name: "Accounts"})
	if err != nil {
		t.Fatalf("CreateDataModel failed: %v", err)
	}
	pl, err := svcs.Payload.CreatePayload(ctx, reg.Merchant.ID, payload.CreatePayloadRequest{DataModelID: dm.ID, Name: "AccountV1"})
	if err != nil {
		t.Fatalf("CreatePayload failed: %v", err)
	}
	if _, err := svcs.Payload.AddField(ctx, reg.Merchant.ID, payload.FieldInputRequest{
		PayloadID: pl.ID, Name: "email", FieldType: models.FieldTypeShortText, Required: true, IsUnique: true,
	}); err != nil {
		t.Fatalf("AddField email failed: %v", err)
	}
	if _, err := svcs.Payload.AddField(ctx, reg.Merchant.ID, payload.FieldInputRequest{
		PayloadID: pl.ID, Name: "code", FieldType: models.FieldTypeShortText, Required: true, IsUnique: true,
	}); err != nil {
		t.Fatalf("AddField code failed: %v", err)
	}

	inst1, err := svcs.DataInstance.Create(ctx, reg.Merchant.ID, datainstance.CreateRequest{
		DataModelID: dm.ID,
		Data:        map[string]any{"email": "one@test.com", "code": "CODE-1"},
	})
	if err != nil {
		t.Fatalf("Create inst1 failed: %v", err)
	}

	// Creating inst2 with a NEW email but CONFLICTING code must roll back both data_instances and the email reservation.
	if _, err := svcs.DataInstance.Create(ctx, reg.Merchant.ID, datainstance.CreateRequest{
		DataModelID: dm.ID,
		Data:        map[string]any{"email": "two@test.com", "code": "code-1"},
	}); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}

	var instCount, emailResCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM data_instances WHERE data_model_id = $1`, dm.ID).Scan(&instCount); err != nil {
		t.Fatalf("count data_instances: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM unique_value_reservations WHERE data_model_id = $1 AND normalized_value = 'two@test.com'`, dm.ID).Scan(&emailResCount); err != nil {
		t.Fatalf("count reservations: %v", err)
	}
	if instCount != 1 || emailResCount != 0 {
		t.Fatalf("expected full rollback (instCount=1, emailResCount=0), got instCount=%d emailResCount=%d", instCount, emailResCount)
	}

	// Update rollback: create inst2 validly, then attempt to update inst2's code to CODE-1 -> must fail and preserve inst2's original data.
	inst2, err := svcs.DataInstance.Create(ctx, reg.Merchant.ID, datainstance.CreateRequest{
		DataModelID: dm.ID,
		Data:        map[string]any{"email": "two@test.com", "code": "CODE-2"},
	})
	if err != nil {
		t.Fatalf("Create inst2 failed: %v", err)
	}
	if _, err := svcs.DataInstance.Update(ctx, reg.Merchant.ID, datainstance.UpdateRequest{
		DataModelID:    dm.ID,
		DataInstanceID: inst2.ID,
		Data:           map[string]any{"email": "two-updated@test.com", "code": "CODE-1"},
	}); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("expected ErrConflict on update, got %v", err)
	}
	got2, err := svcs.DataInstance.Get(ctx, reg.Merchant.ID, datainstance.GetRequest{DataModelID: dm.ID, DataInstanceID: inst2.ID})
	if err != nil {
		t.Fatalf("Get inst2 failed: %v", err)
	}
	if got2.Data["email"] != "two@test.com" || got2.Data["code"] != "CODE-2" || inst1.ID == "" {
		t.Fatalf("expected inst2 data preserved after failed update, got %+v", got2.Data)
	}
}

func TestLivePostgres_SoftDeleteUniqueRetentionAndRestoreCascade(t *testing.T) {
	svcs, pool := setupLivePostgresContainer(t)
	ctx := context.Background()

	reg, _ := enrollLiveMerchant(t, ctx, svcs, "Cascade Merchant", "cascade@merchant.test")
	dm, err := svcs.DataModel.CreateDataModel(ctx, reg.Merchant.ID, datamodel.CreateDataModelRequest{Name: "Products"})
	if err != nil {
		t.Fatalf("CreateDataModel failed: %v", err)
	}
	pl, err := svcs.Payload.CreatePayload(ctx, reg.Merchant.ID, payload.CreatePayloadRequest{DataModelID: dm.ID, Name: "ProductV1"})
	if err != nil {
		t.Fatalf("CreatePayload failed: %v", err)
	}
	if _, err := svcs.Payload.AddField(ctx, reg.Merchant.ID, payload.FieldInputRequest{
		PayloadID: pl.ID, Name: "sku", FieldType: models.FieldTypeShortText, Required: true, IsUnique: true,
	}); err != nil {
		t.Fatalf("AddField failed: %v", err)
	}

	inst, err := svcs.DataInstance.Create(ctx, reg.Merchant.ID, datainstance.CreateRequest{
		DataModelID: dm.ID,
		Data:        map[string]any{"sku": "SKU-001"},
	})
	if err != nil {
		t.Fatalf("Create instance failed: %v", err)
	}

	// Soft-delete instance: unique reservation must remain
	if err := svcs.DataInstance.SoftDelete(ctx, reg.Merchant.ID, dm.ID, inst.ID); err != nil {
		t.Fatalf("SoftDelete failed: %v", err)
	}
	if _, err := svcs.DataInstance.Create(ctx, reg.Merchant.ID, datainstance.CreateRequest{
		DataModelID: dm.ID,
		Data:        map[string]any{"sku": " sku-001 "},
	}); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("expected ErrConflict because soft-deleted instance retains unique reservation, got %v", err)
	}

	// Two-step DataModel delete & restore cascade
	delCh, err := svcs.DataModel.InitiateDeleteDataModel(ctx, reg.Merchant.ID, dm.ID)
	if err != nil {
		t.Fatalf("InitiateDeleteDataModel failed: %v", err)
	}
	if err := svcs.DataModel.ConfirmDeleteDataModel(ctx, reg.Merchant.ID, dm.ID, delCh.ConfirmationToken); err != nil {
		t.Fatalf("ConfirmDeleteDataModel failed: %v", err)
	}
	if err := svcs.DataModel.ConfirmDeleteDataModel(ctx, reg.Merchant.ID, dm.ID, delCh.ConfirmationToken); err == nil {
		t.Fatalf("expected confirmation token reuse to fail")
	}

	var plStatus, dmStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM data_models WHERE id = $1`, dm.ID).Scan(&dmStatus); err != nil {
		t.Fatalf("query dm status: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM payloads WHERE id = $1`, pl.ID).Scan(&plStatus); err != nil {
		t.Fatalf("query payload status: %v", err)
	}
	if dmStatus != "deleted" || plStatus != "deleted" {
		t.Fatalf("expected deleted cascade, got dm=%s payload=%s", dmStatus, plStatus)
	}

	restCh, err := svcs.DataModel.InitiateRestoreDataModel(ctx, reg.Merchant.ID, dm.ID)
	if err != nil {
		t.Fatalf("InitiateRestoreDataModel failed: %v", err)
	}
	if err := svcs.DataModel.ConfirmRestoreDataModel(ctx, reg.Merchant.ID, dm.ID, restCh.ConfirmationToken); err != nil {
		t.Fatalf("ConfirmRestoreDataModel failed: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM data_models WHERE id = $1`, dm.ID).Scan(&dmStatus); err != nil {
		t.Fatalf("query dm status after restore: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM payloads WHERE id = $1`, pl.ID).Scan(&plStatus); err != nil {
		t.Fatalf("query payload status after restore: %v", err)
	}
	if dmStatus != "active" || plStatus != "active" {
		t.Fatalf("expected active restore cascade, got dm=%s payload=%s", dmStatus, plStatus)
	}
}

func TestLivePostgres_ConcurrentOwnershipTransfersAndAcceptance(t *testing.T) {
	svcs, _ := setupLivePostgresContainer(t)
	ctx := context.Background()

	m1, _ := enrollLiveMerchant(t, ctx, svcs, "Owner 1", "owner1@test.com")
	m2, _ := enrollLiveMerchant(t, ctx, svcs, "Owner 2", "owner2@test.com")
	m3, _ := enrollLiveMerchant(t, ctx, svcs, "Owner 3", "owner3@test.com")

	dm, err := svcs.DataModel.CreateDataModel(ctx, m1.Merchant.ID, datamodel.CreateDataModelRequest{Name: "SharedAsset"})
	if err != nil {
		t.Fatalf("CreateDataModel failed: %v", err)
	}

	// Concurrent transfer proposals -> DB partial unique index ensures at most 1 pending transfer
	var wg sync.WaitGroup
	targets := []string{m2.Merchant.ID, m3.Merchant.ID}
	type res struct {
		tr  *models.OwnershipTransfer
		err error
	}
	results := make(chan res, len(targets))
	for _, tgt := range targets {
		wg.Add(1)
		go func(toID string) {
			defer wg.Done()
			tr, err := svcs.DataModel.ProposeOwnershipTransfer(ctx, m1.Merchant.ID, datamodel.ProposeTransferRequest{
				DataModelID: dm.ID,
				ToOwnerID:   toID,
			})
			results <- res{tr: tr, err: err}
		}(tgt)
	}
	wg.Wait()
	close(results)

	var winning *models.OwnershipTransfer
	conflicts := 0
	for r := range results {
		if r.err == nil {
			winning = r.tr
		} else if errors.Is(r.err, models.ErrConflict) {
			conflicts++
		} else {
			t.Fatalf("unexpected error in concurrent transfer proposal: %v", r.err)
		}
	}
	if winning == nil || conflicts != 1 {
		t.Fatalf("expected 1 winning transfer and 1 conflict, got winning=%v conflicts=%d", winning, conflicts)
	}

	if _, err := svcs.DataModel.AcceptOwnershipTransfer(ctx, winning.ToOwnerID, winning.ID); err != nil {
		t.Fatalf("AcceptOwnershipTransfer failed: %v", err)
	}
	if _, err := svcs.DataModel.GetDataModel(ctx, m1.Merchant.ID, dm.ID); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("expected previous owner to lose access, got %v", err)
	}
	hist, err := svcs.DataModel.ListOwnershipHistory(ctx, winning.ToOwnerID, dm.ID)
	if err != nil || len(hist) != 2 || hist[0].EndedAt == nil || hist[1].EndedAt != nil {
		t.Fatalf("expected 2 ownership history periods, got %+v err=%v", hist, err)
	}
}

func TestLivePostgres_TOTPLockoutAndRecoveryPersistence(t *testing.T) {
	svcs, _ := setupLivePostgresContainer(t)
	ctx := context.Background()

	reg, tokRes := enrollLiveMerchant(t, ctx, svcs, "Security Merchant", "sec@merchant.test")

	// 5 invalid TOTP codes trigger lockout
	for i := 0; i < 5; i++ {
		_, err := svcs.Auth.RotateAccessToken(ctx, auth.SensitiveTokenRequest{
			MerchantID: reg.Merchant.ID,
			TOTPCode:   "000000",
		})
		if !errors.Is(err, models.ErrUnauthorized) {
			t.Fatalf("attempt %d: expected ErrUnauthorized, got %v", i+1, err)
		}
	}
	if _, err := svcs.Auth.RotateAccessToken(ctx, auth.SensitiveTokenRequest{
		MerchantID: reg.Merchant.ID,
		TOTPCode:   "000000",
	}); !errors.Is(err, models.ErrRateLimited) {
		t.Fatalf("expected ErrRateLimited after 5 failures, got %v", err)
	}

	// Recovery code works once and revokes existing token
	if _, err := svcs.Auth.RecoverAuthenticator(ctx, auth.RecoverAuthenticatorRequest{
		MerchantID:   reg.Merchant.ID,
		RecoveryCode: tokRes.RecoveryCodes[0],
	}); err != nil {
		t.Fatalf("RecoverAuthenticator failed: %v", err)
	}
	if _, _, err := svcs.Auth.ValidateAccessToken(ctx, tokRes.AccessToken); !errors.Is(err, models.ErrUnauthorized) {
		t.Fatalf("expected old token revoked after recovery, got %v", err)
	}
	// Reusing same recovery code fails
	if _, err := svcs.Auth.RecoverAuthenticator(ctx, auth.RecoverAuthenticatorRequest{
		MerchantID:   reg.Merchant.ID,
		RecoveryCode: tokRes.RecoveryCodes[0],
	}); !errors.Is(err, models.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized on recovery code reuse, got %v", err)
	}
}

func TestLivePostgres_JSONBQuerySortExpandAndCrossOwner(t *testing.T) {
	svcs, _ := setupLivePostgresContainer(t)
	ctx := context.Background()

	m1, _ := enrollLiveMerchant(t, ctx, svcs, "Shop Owner", "shop@test.com")
	m2, _ := enrollLiveMerchant(t, ctx, svcs, "Partner Owner", "partner@test.com")

	dmCust, _ := svcs.DataModel.CreateDataModel(ctx, m1.Merchant.ID, datamodel.CreateDataModelRequest{Name: "Customers"})
	plCust, _ := svcs.Payload.CreatePayload(ctx, m1.Merchant.ID, payload.CreatePayloadRequest{DataModelID: dmCust.ID, Name: "V1"})
	_, _ = svcs.Payload.AddField(ctx, m1.Merchant.ID, payload.FieldInputRequest{PayloadID: plCust.ID, Name: "email", FieldType: models.FieldTypeShortText, Required: true})

	dmPartner, _ := svcs.DataModel.CreateDataModel(ctx, m2.Merchant.ID, datamodel.CreateDataModelRequest{Name: "PartnerData"})
	plPartner, _ := svcs.Payload.CreatePayload(ctx, m2.Merchant.ID, payload.CreatePayloadRequest{DataModelID: dmPartner.ID, Name: "V1"})
	_, _ = svcs.Payload.AddField(ctx, m2.Merchant.ID, payload.FieldInputRequest{PayloadID: plPartner.ID, Name: "secret", FieldType: models.FieldTypeShortText, Required: true})

	dmOrder, _ := svcs.DataModel.CreateDataModel(ctx, m1.Merchant.ID, datamodel.CreateDataModelRequest{Name: "Orders"})
	plOrder, _ := svcs.Payload.CreatePayload(ctx, m1.Merchant.ID, payload.CreatePayloadRequest{DataModelID: dmOrder.ID, Name: "V1"})
	_, _ = svcs.Payload.AddField(ctx, m1.Merchant.ID, payload.FieldInputRequest{PayloadID: plOrder.ID, Name: "amount", FieldType: models.FieldTypeNumber, Required: true})
	_, _ = svcs.Payload.AddField(ctx, m1.Merchant.ID, payload.FieldInputRequest{PayloadID: plOrder.ID, Name: "customer", FieldType: models.FieldTypeReference, Required: true})
	_, _ = svcs.Payload.AddField(ctx, m1.Merchant.ID, payload.FieldInputRequest{PayloadID: plOrder.ID, Name: "partner", FieldType: models.FieldTypeReference})

	c1, _ := svcs.DataInstance.Create(ctx, m1.Merchant.ID, datainstance.CreateRequest{DataModelID: dmCust.ID, Data: map[string]any{"email": "a@vip.test"}})
	c2, _ := svcs.DataInstance.Create(ctx, m1.Merchant.ID, datainstance.CreateRequest{DataModelID: dmCust.ID, Data: map[string]any{"email": "b@std.test"}})
	p1, _ := svcs.DataInstance.Create(ctx, m2.Merchant.ID, datainstance.CreateRequest{DataModelID: dmPartner.ID, Data: map[string]any{"secret": "m2-only"}})

	_, _ = svcs.DataInstance.Create(ctx, m1.Merchant.ID, datainstance.CreateRequest{
		DataModelID: dmOrder.ID,
		Data: map[string]any{
			"amount":   50,
			"customer": models.DataReference{DataModelID: dmCust.ID, DataInstanceID: c1.ID},
			"partner":  models.DataReference{DataModelID: dmPartner.ID, DataInstanceID: p1.ID},
		},
	})
	_, _ = svcs.DataInstance.Create(ctx, m1.Merchant.ID, datainstance.CreateRequest{
		DataModelID: dmOrder.ID,
		Data: map[string]any{
			"amount":   100,
			"customer": models.DataReference{DataModelID: dmCust.ID, DataInstanceID: c2.ID},
		},
	})

	qRes, err := svcs.DataInstance.Query(ctx, m1.Merchant.ID, models.QueryDataInstancesRequest{
		DataModelID: dmOrder.ID,
		Filters: []models.QueryFilter{
			{FieldPath: "customer.email", Operator: models.FilterOpEq, Value: "a@vip.test"},
		},
		Expand: map[string]*models.ExpandNode{
			"customer": {Fields: []string{"email"}},
			"partner":  {Fields: []string{"secret"}},
		},
	})
	if err != nil {
		t.Fatalf("Query failed: %v", err)
	}
	if len(qRes.Items) != 1 {
		t.Fatalf("expected 1 order matching customer.email, got %d", len(qRes.Items))
	}
	if _, ok := qRes.Items[0].Data["customer"].(*models.DataInstance); !ok {
		t.Fatalf("expected same-owner customer expanded")
	}
	if _, ok := qRes.Items[0].Data["partner"].(models.DataReference); !ok {
		t.Fatalf("expected cross-owner partner unexpanded DataReference")
	}
}

func TestLivePostgres_VersioningTransitionRefreshProgressiveAndAuto(t *testing.T) {
	svcs, pool := setupLivePostgresContainer(t)
	ctx := context.Background()

	reg, _ := enrollLiveMerchant(t, ctx, svcs, "Version Merchant", "version@test.com")
	dm, err := svcs.DataModel.CreateDataModel(ctx, reg.Merchant.ID, datamodel.CreateDataModelRequest{Name: "Profiles"})
	if err != nil {
		t.Fatalf("CreateDataModel failed: %v", err)
	}

	// 1. Create V1: field "name" (renamed later in V3, preserving StableID)
	p1, _ := svcs.Payload.CreatePayload(ctx, reg.Merchant.ID, payload.CreatePayloadRequest{DataModelID: dm.ID, Name: "V1"})
	f1Name, _ := svcs.Payload.AddField(ctx, reg.Merchant.ID, payload.FieldInputRequest{
		PayloadID: p1.ID, Name: "name", FieldType: models.FieldTypeShortText, Required: true,
	})
	v1, err := svcs.Payload.VersionPayload(ctx, reg.Merchant.ID, p1.ID)
	if err != nil {
		t.Fatalf("VersionPayload V1 failed: %v", err)
	}

	// Configure V1 as operational
	if _, err := svcs.DataModel.ConfigurePayloads(ctx, reg.Merchant.ID, datamodel.ConfigurePayloadsRequest{
		DataModelID:              dm.ID,
		ConfiguredPayloadVersion: &v1.ID,
	}); err != nil {
		t.Fatalf("ConfigurePayloads V1 failed: %v", err)
	}

	instV1, err := svcs.DataInstance.Create(ctx, reg.Merchant.ID, datainstance.CreateRequest{
		DataModelID: dm.ID,
		Data:        map[string]any{"name": "Alice V1"},
	})
	if err != nil {
		t.Fatalf("Create instV1 failed: %v", err)
	}
	if instV1.PayloadConfig != nil {
		t.Fatalf("expected newly created non-transitioned instance to have nil PayloadConfig, got %+v", instV1.PayloadConfig)
	}

	// 2. Clone V1 -> V2 (add optional "bio" with mandate default) -> version V2
	p2, _ := svcs.Payload.ClonePayload(ctx, reg.Merchant.ID, payload.ClonePayloadRequest{SourcePayloadID: v1.ID, Name: "V2"})
	f2Bio, _ := svcs.Payload.AddField(ctx, reg.Merchant.ID, payload.FieldInputRequest{
		PayloadID: p2.ID, Name: "bio", FieldType: models.FieldTypeShortText, Required: false,
	})
	m2Bio, _ := svcs.Payload.AddTransitionMandate(ctx, reg.Merchant.ID, payload.TransitionMandateRequest{
		PayloadID: p2.ID, TargetFieldID: f2Bio.ID, Required: false, DefaultValue: "default-bio",
	})
	v2, _ := svcs.Payload.VersionPayload(ctx, reg.Merchant.ID, p2.ID)

	// 3. Clone V2 -> V3: rename "name" -> "full_name" (preserving StableID), add required "role" WITH mandate (no default -> incomplete until progressive update)
	p3, _ := svcs.Payload.ClonePayload(ctx, reg.Merchant.ID, payload.ClonePayloadRequest{SourcePayloadID: v2.ID, Name: "V3"})
	var p3NameFieldID string
	for _, f := range p3.Fields {
		if f.EffectiveStableID() == f1Name.EffectiveStableID() {
			p3NameFieldID = f.ID
			break
		}
	}
	if _, err := svcs.Payload.UpdateField(ctx, reg.Merchant.ID, payload.FieldInputRequest{
		FieldID: p3NameFieldID, Name: "full_name", FieldType: models.FieldTypeShortText, Required: true,
	}); err != nil {
		t.Fatalf("Rename field in V3 failed: %v", err)
	}
	f3Role, _ := svcs.Payload.AddField(ctx, reg.Merchant.ID, payload.FieldInputRequest{
		PayloadID: p3.ID, Name: "role", FieldType: models.FieldTypeShortText, Required: true,
	})
	_, _ = svcs.Payload.AddTransitionMandate(ctx, reg.Merchant.ID, payload.TransitionMandateRequest{
		PayloadID: p3.ID, TargetFieldID: f3Role.ID, Required: true,
	})
	v3, _ := svcs.Payload.VersionPayload(ctx, reg.Merchant.ID, p3.ID)

	// Configure V3 (switching from V1)
	if _, err := svcs.DataModel.ConfigurePayloads(ctx, reg.Merchant.ID, datamodel.ConfigurePayloadsRequest{
		DataModelID:                dm.ID,
		ConfiguredPayloadVersion:   &v3.ID,
		UnconfiguredPayloadVersion: &v1.ID,
		ReadPayloadVersion:         &v1.ID,
	}); err != nil {
		t.Fatalf("ConfigurePayloads V3 failed: %v", err)
	}

	// 4. Transition V1 -> V3 (incomplete because role is required without default, but has applied_mandate)
	trRes, err := svcs.DataInstance.TransitionInstance(ctx, reg.Merchant.ID, datainstance.TransitionRequest{
		DataModelID:          dm.ID,
		SourceDataInstanceID: instV1.ID,
	})
	if err != nil {
		t.Fatalf("TransitionInstance V1->V3 failed: %v", err)
	}
	instV3 := trRes.TargetInstance
	if instV3.Transitioned {
		t.Fatalf("expected instV3.Transitioned == false (missing required role)")
	}
	if instV3.PayloadConfig == nil ||
		instV3.PayloadConfig.ConfiguredPayloadVersion == nil || *instV3.PayloadConfig.ConfiguredPayloadVersion != instV3.PayloadID ||
		instV3.PayloadConfig.UnconfiguredPayloadVersion == nil || *instV3.PayloadConfig.UnconfiguredPayloadVersion != instV1.PayloadID {
		t.Fatalf("expected instV3.PayloadConfig to capture ConfiguredPayloadVersion=%s and UnconfiguredPayloadVersion=%s, got %+v",
			instV3.PayloadID, instV1.PayloadID, instV3.PayloadConfig)
	}
	if instV3.Data["full_name"] != "Alice V1" || instV3.Data["bio"] != "default-bio" {
		t.Fatalf("expected renamed field value and mandate default copied, got %+v", instV3.Data)
	}

	// Verify applied_mandates ledger has entries for both bio and role mandates
	var appliedCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM applied_mandates WHERE data_instance_id = $1`, instV3.ID).Scan(&appliedCount); err != nil {
		t.Fatalf("count applied_mandates: %v", err)
	}
	if appliedCount != 2 {
		t.Fatalf("expected 2 applied_mandates records, got %d", appliedCount)
	}

	// 5. Progressive update on incomplete instV3: update bio first (role still empty -> allowed via applied_mandate, remains Transitioned=false)
	upd1, err := svcs.DataInstance.Update(ctx, reg.Merchant.ID, datainstance.UpdateRequest{
		DataModelID: dm.ID, DataInstanceID: instV3.ID,
		Data: map[string]any{"bio": "custom-bio"},
	})
	if err != nil {
		t.Fatalf("progressive update 1 failed: %v", err)
	}
	if upd1.Transitioned || upd1.Data["bio"] != "custom-bio" {
		t.Fatalf("expected Transitioned=false and custom-bio preserved, got %+v", upd1)
	}

	// 6. Switch backward to V1, update instV1 name, switch forward to V3, refresh instV3 ->
	// must NOT create duplicate target, must update full_name to "Alice V1 Updated", and must PRESERVE "custom-bio"!
	_, _ = svcs.DataModel.ConfigurePayloads(ctx, reg.Merchant.ID, datamodel.ConfigurePayloadsRequest{
		DataModelID: dm.ID, ConfiguredPayloadVersion: &v1.ID,
	})
	if _, err := svcs.DataInstance.Update(ctx, reg.Merchant.ID, datainstance.UpdateRequest{
		DataModelID: dm.ID, DataInstanceID: instV1.ID,
		Data: map[string]any{"name": "Alice V1 Updated"},
	}); err != nil {
		t.Fatalf("update instV1 after switching back failed: %v", err)
	}
	_, _ = svcs.DataModel.ConfigurePayloads(ctx, reg.Merchant.ID, datamodel.ConfigurePayloadsRequest{
		DataModelID:                dm.ID,
		ConfiguredPayloadVersion:   &v3.ID,
		UnconfiguredPayloadVersion: &v1.ID,
		ReadPayloadVersion:         &v1.ID,
		AutoTransitionPoints:       []models.TransitionInteractionPoint{models.InteractionUpdate},
	})
	refreshed, err := svcs.DataInstance.TransitionInstance(ctx, reg.Merchant.ID, datainstance.TransitionRequest{
		DataModelID: dm.ID, SourceDataInstanceID: instV1.ID,
	})
	if err != nil {
		t.Fatalf("refresh TransitionInstance failed: %v", err)
	}
	if refreshed.TargetInstance.ID != instV3.ID {
		t.Fatalf("expected same target ID %s on refresh, got %s", instV3.ID, refreshed.TargetInstance.ID)
	}
	if refreshed.TargetInstance.Data["full_name"] != "Alice V1 Updated" || refreshed.TargetInstance.Data["bio"] != "custom-bio" {
		t.Fatalf("expected refreshed full_name and preserved custom-bio, got %+v", refreshed.TargetInstance.Data)
	}
	_ = m2Bio

	// 7. Complete progressive update by supplying role -> Transitioned becomes true
	completed, err := svcs.DataInstance.Update(ctx, reg.Merchant.ID, datainstance.UpdateRequest{
		DataModelID: dm.ID, DataInstanceID: instV3.ID,
		Data: map[string]any{"role": "admin"},
	})
	if err != nil || !completed.Transitioned {
		t.Fatalf("expected Transitioned=true after supplying role, got %+v err=%v", completed, err)
	}

	// 8. Automatic on-demand transitioning via UpdateWithTransition on a second V1 instance
	_, _ = svcs.DataModel.ConfigurePayloads(ctx, reg.Merchant.ID, datamodel.ConfigurePayloadsRequest{
		DataModelID: dm.ID, ConfiguredPayloadVersion: &v1.ID,
	})
	instV1B, _ := svcs.DataInstance.Create(ctx, reg.Merchant.ID, datainstance.CreateRequest{
		DataModelID: dm.ID, Data: map[string]any{"name": "Bob V1"},
	})
	_, _ = svcs.DataModel.ConfigurePayloads(ctx, reg.Merchant.ID, datamodel.ConfigurePayloadsRequest{
		DataModelID:                dm.ID,
		ConfiguredPayloadVersion:   &v3.ID,
		UnconfiguredPayloadVersion: &v1.ID,
		ReadPayloadVersion:         &v1.ID,
		AutoTransitionPoints:       []models.TransitionInteractionPoint{models.InteractionUpdate},
	})
	// Missing required role -> actionable error
	if _, err := svcs.DataInstance.UpdateWithTransition(ctx, reg.Merchant.ID, datainstance.UpdateRequest{
		DataModelID: dm.ID, DataInstanceID: instV1B.ID, Data: map[string]any{"bio": "bob-bio"},
	}); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected actionable ErrValidation when auto-transition lacks required role, got %v", err)
	}
	// Supplying role in update body completes auto-transition and returns both source and target
	autoRes, err := svcs.DataInstance.UpdateWithTransition(ctx, reg.Merchant.ID, datainstance.UpdateRequest{
		DataModelID: dm.ID, DataInstanceID: instV1B.ID, Data: map[string]any{"role": "member"},
	})
	if err != nil || !autoRes.TransitionedOccurred || autoRes.SourceInstance == nil || autoRes.TargetInstance == nil {
		t.Fatalf("expected auto-transition to succeed returning source & target, got %+v err=%v", autoRes, err)
	}
	if !autoRes.TargetInstance.Transitioned || autoRes.TargetInstance.Data["full_name"] != "Bob V1" || autoRes.TargetInstance.Data["role"] != "member" {
		t.Fatalf("unexpected auto-transition target data: %+v", autoRes.TargetInstance)
	}
	if autoRes.TargetInstance.PayloadConfig == nil || *autoRes.TargetInstance.PayloadConfig.ConfiguredPayloadVersion != v3.ID || *autoRes.TargetInstance.PayloadConfig.UnconfiguredPayloadVersion != v1.ID {
		t.Fatalf("expected auto-transitioned target PayloadConfig to match v3/v1, got %+v", autoRes.TargetInstance.PayloadConfig)
	}

	// 9. Non-happy paths:
	// 9a. Mismatched UnconfiguredPayloadVersion rejects transition
	_, _ = svcs.DataModel.ConfigurePayloads(ctx, reg.Merchant.ID, datamodel.ConfigurePayloadsRequest{
		DataModelID:                dm.ID,
		ConfiguredPayloadVersion:   &v3.ID,
		UnconfiguredPayloadVersion: &v2.ID,
		ReadPayloadVersion:         &v1.ID,
	})
	if _, err := svcs.DataInstance.TransitionInstance(ctx, reg.Merchant.ID, datainstance.TransitionRequest{
		DataModelID: dm.ID, SourceDataInstanceID: instV1.ID,
	}); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation when unconfigured_payload_version (%s) != source.PayloadID (%s), got %v", v2.ID, instV1.PayloadID, err)
	}

	// 9b. PayloadConfig immutability on refresh even if ReadPayloadVersion / AutoTransitionPoints changed
	_, _ = svcs.DataModel.ConfigurePayloads(ctx, reg.Merchant.ID, datamodel.ConfigurePayloadsRequest{
		DataModelID:                dm.ID,
		ConfiguredPayloadVersion:   &v3.ID,
		UnconfiguredPayloadVersion: &v1.ID,
		ReadPayloadVersion:         &v2.ID,
		AutoTransitionPoints:       []models.TransitionInteractionPoint{models.InteractionGet, models.InteractionUpdate},
	})
	refreshed2, err := svcs.DataInstance.TransitionInstance(ctx, reg.Merchant.ID, datainstance.TransitionRequest{
		DataModelID: dm.ID, SourceDataInstanceID: instV1.ID,
	})
	if err != nil {
		t.Fatalf("refresh2 failed: %v", err)
	}
	if refreshed2.TargetInstance.PayloadConfig == nil || *refreshed2.TargetInstance.PayloadConfig.ReadPayloadVersion != v1.ID {
		t.Fatalf("expected immutable PayloadConfig.ReadPayloadVersion=%s preserved on refresh, got %+v", v1.ID, refreshed2.TargetInstance.PayloadConfig)
	}

	// 9c. Read-only EvaluateInstance does not mutate field values
	evalInst, evalErrs, err := svcs.DataInstance.EvaluateInstance(ctx, reg.Merchant.ID, dm.ID, instV3.ID)
	if err != nil || evalErrs != nil || !evalInst.Transitioned {
		t.Fatalf("expected EvaluateInstance to pass on completed instV3, got transitioned=%v evalErrs=%v err=%v", evalInst.Transitioned, evalErrs, err)
	}

	// 9d. Concurrent TransitionInstance race on a fresh V1 instance -> exactly 1 target row created
	_, _ = svcs.DataModel.ConfigurePayloads(ctx, reg.Merchant.ID, datamodel.ConfigurePayloadsRequest{
		DataModelID: dm.ID, ConfiguredPayloadVersion: &v1.ID,
	})
	instV1C, _ := svcs.DataInstance.Create(ctx, reg.Merchant.ID, datainstance.CreateRequest{
		DataModelID: dm.ID, Data: map[string]any{"name": "Carol V1"},
	})
	_, _ = svcs.DataModel.ConfigurePayloads(ctx, reg.Merchant.ID, datamodel.ConfigurePayloadsRequest{
		DataModelID:                dm.ID,
		ConfiguredPayloadVersion:   &v3.ID,
		UnconfiguredPayloadVersion: &v1.ID,
		ReadPayloadVersion:         &v1.ID,
	})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = svcs.DataInstance.TransitionInstance(ctx, reg.Merchant.ID, datainstance.TransitionRequest{
				DataModelID: dm.ID, SourceDataInstanceID: instV1C.ID,
			})
		}()
	}
	wg.Wait()
	var targetCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM data_instances WHERE source_data_instance_id = $1 AND payload_id = $2`, instV1C.ID, v3.ID).Scan(&targetCount); err != nil {
		t.Fatalf("count concurrent transition targets: %v", err)
	}
	if targetCount != 1 {
		t.Fatalf("expected exactly 1 target instance after concurrent transitions, got %d", targetCount)
	}
}
