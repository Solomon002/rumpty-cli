package db_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/cloverworks-hq/rumpty-cli/internal/api"
	"github.com/cloverworks-hq/rumpty-cli/internal/api/mocks"
	"github.com/cloverworks-hq/rumpty-cli/internal/config"
	"github.com/cloverworks-hq/rumpty-cli/internal/db"
)

func resizeDatabase() api.Database {
	d := testDatabase()
	d.PlanSlug = "database-playground-lag-1"
	d.StorageGiB = 1
	return d
}

func testPlans() []api.DatabasePlan {
	return []api.DatabasePlan{
		{Name: "Playground", Slug: "database-playground-lag-1", Engine: "postgres", ZoneSlug: "lag-1", VCPU: 1, MemoryMiB: 256, IncludedDiskGiB: 1, Available: true},
		{Name: "Seed", Slug: "database-seed-lag-1", Engine: "postgres", ZoneSlug: "lag-1", VCPU: 1, MemoryMiB: 512, IncludedDiskGiB: 5, MonthlyPriceCents: 200, Currency: "USD", Available: true},
		{Name: "Seed", Slug: "database-seed-abv-1", Engine: "postgres", ZoneSlug: "abv-1", VCPU: 1, MemoryMiB: 512, IncludedDiskGiB: 5, MonthlyPriceCents: 200, Currency: "USD", Available: true},
		{Name: "Seed", Slug: "database-mysql-seed-lag-1", Engine: "mysql", ZoneSlug: "lag-1", VCPU: 1, MemoryMiB: 512, IncludedDiskGiB: 5, Available: true},
	}
}

func expectResize(mock *mocks.MockClientAPI, dbs []api.Database, plans []api.DatabasePlan) {
	mock.EXPECT().ListDatabases(gomock.Any(), "prod-team").Return(dbs, nil)
	mock.EXPECT().ListDatabasePlans(gomock.Any()).Return(plans, nil)
}

func TestResize_withYesResizesAndWaits(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	expectResize(mock, []api.Database{resizeDatabase()}, testPlans())
	mock.EXPECT().ResizeDatabase(gomock.Any(), "prod-team", "db-1", "database-seed-lag-1", gomock.Any()).
		Return(api.DatabaseOperationResult{OperationID: "op-1"}, nil)
	mock.EXPECT().GetOperation(gomock.Any(), "prod-team", "op-1").Return(api.Operation{UID: "op-1", Status: "succeeded"}, nil)

	rt, out := newDeleteRuntime(t, mock, strings.NewReader(""))
	require.NoError(t, db.Resize(context.Background(), rt, "prod-db", "Seed", true))
	assert.Contains(t, out.String(), "Resized prod-db to Seed")
}

func TestResize_acceptsExactSlugInAnyCase(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	expectResize(mock, []api.Database{resizeDatabase()}, testPlans())
	mock.EXPECT().ResizeDatabase(gomock.Any(), "prod-team", "db-1", "database-seed-abv-1", gomock.Any()).
		Return(api.DatabaseOperationResult{OperationID: "op-1"}, nil)
	mock.EXPECT().GetOperation(gomock.Any(), "prod-team", "op-1").Return(api.Operation{Status: "succeeded"}, nil)

	rt, _ := newDeleteRuntime(t, mock, strings.NewReader(""))
	require.NoError(t, db.Resize(context.Background(), rt, "prod-db", "DATABASE-SEED-ABV-1", true))
}

func TestResize_refusesWithoutConfirmationWhenNotInteractive(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t)) // no ResizeDatabase call expected
	expectResize(mock, []api.Database{resizeDatabase()}, testPlans())

	rt, _ := newDeleteRuntime(t, mock, strings.NewReader(""))
	err := db.Resize(context.Background(), rt, "prod-db", "Seed", false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--yes")
}

func TestResize_planIsRequired(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t)) // no calls expected
	rt, _ := newDeleteRuntime(t, mock, strings.NewReader(""))
	err := db.Resize(context.Background(), rt, "prod-db", "  ", true)
	var usage *config.UsageError
	assert.ErrorAs(t, err, &usage)
}

func TestResize_unknownPlanListsThePlansOfThatEngineAndZone(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	expectResize(mock, []api.Database{resizeDatabase()}, testPlans())

	rt, _ := newDeleteRuntime(t, mock, strings.NewReader(""))
	err := db.Resize(context.Background(), rt, "prod-db", "Giant", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `no postgres database plan "Giant"`)
	assert.Contains(t, err.Error(), "Playground, Seed")
}

func TestResize_neverPicksAPlanOfAnotherEngine(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	expectResize(mock, []api.Database{resizeDatabase()}, testPlans())

	rt, _ := newDeleteRuntime(t, mock, strings.NewReader(""))
	err := db.Resize(context.Background(), rt, "prod-db", "database-mysql-seed-lag-1", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no postgres database plan")
}

func TestResize_sameNameInTwoZonesNeedsTheSlugOnlyWhenBothInZone(t *testing.T) {
	plans := testPlans()
	plans = append(plans, api.DatabasePlan{Name: "Seed", Slug: "database-seed-lag-1-b", Engine: "postgres", ZoneSlug: "lag-1", IncludedDiskGiB: 5, Available: true})
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	expectResize(mock, []api.Database{resizeDatabase()}, plans)

	rt, _ := newDeleteRuntime(t, mock, strings.NewReader(""))
	err := db.Resize(context.Background(), rt, "prod-db", "Seed", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "use the slug")
}

func TestResize_alreadyOnThatPlan(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	expectResize(mock, []api.Database{resizeDatabase()}, testPlans())

	rt, _ := newDeleteRuntime(t, mock, strings.NewReader(""))
	err := db.Resize(context.Background(), rt, "prod-db", "playground", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already on the Playground plan")
}

func TestResize_storageOnlyGrows(t *testing.T) {
	d := resizeDatabase()
	d.PlanSlug, d.StorageGiB = "database-seed-lag-1", 20
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	expectResize(mock, []api.Database{d}, testPlans())

	rt, _ := newDeleteRuntime(t, mock, strings.NewReader(""))
	err := db.Resize(context.Background(), rt, "prod-db", "database-playground-lag-1", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "storage only grows")
	assert.Contains(t, err.Error(), "at least 20 GiB")
}

func TestResize_databaseMustBeReady(t *testing.T) {
	d := resizeDatabase()
	d.Status = "provisioning"
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	mock.EXPECT().ListDatabases(gomock.Any(), "prod-team").Return([]api.Database{d}, nil) // plans are not even needed

	rt, _ := newDeleteRuntime(t, mock, strings.NewReader(""))
	err := db.Resize(context.Background(), rt, "prod-db", "Seed", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "must be ready")
}

func TestResize_unknownDatabase(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	mock.EXPECT().ListDatabases(gomock.Any(), "prod-team").Return([]api.Database{}, nil)

	rt, _ := newDeleteRuntime(t, mock, strings.NewReader(""))
	err := db.Resize(context.Background(), rt, "nope", "Seed", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestResize_reportsAFailedOperation(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	expectResize(mock, []api.Database{resizeDatabase()}, testPlans())
	mock.EXPECT().ResizeDatabase(gomock.Any(), "prod-team", "db-1", "database-seed-lag-1", gomock.Any()).
		Return(api.DatabaseOperationResult{OperationID: "op-1"}, nil)
	mock.EXPECT().GetOperation(gomock.Any(), "prod-team", "op-1").Return(api.Operation{Status: "failed"}, nil)

	rt, _ := newDeleteRuntime(t, mock, strings.NewReader(""))
	err := db.Resize(context.Background(), rt, "prod-db", "Seed", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "resize of prod-db failed")
}

func TestResize_apiErrorNamesTheDatabase(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	expectResize(mock, []api.Database{resizeDatabase()}, testPlans())
	mock.EXPECT().ResizeDatabase(gomock.Any(), "prod-team", "db-1", "database-seed-lag-1", gomock.Any()).
		Return(api.DatabaseOperationResult{}, errors.New("database is not available for this action"))

	rt, _ := newDeleteRuntime(t, mock, strings.NewReader(""))
	err := db.Resize(context.Background(), rt, "prod-db", "Seed", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "resize prod-db")
	assert.Contains(t, err.Error(), "not available for this action")
}
