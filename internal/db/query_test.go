package db_test

import (
	"context"
	"encoding/json"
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
	"github.com/cloverworks-hq/rumpty-cli/internal/term"
)

func strp(s string) *string { return &s }

func ordersResult() api.DatabaseQueryResult {
	return api.DatabaseQueryResult{
		Columns:    []api.DatabaseQueryColumn{{Name: "id", Type: "int8"}, {Name: "note", Type: "text"}},
		Rows:       [][]*string{{strp("12650"), strp("paid")}, {strp("12649"), nil}},
		RowCount:   2,
		Command:    "SELECT 2",
		DurationMS: 4,
	}
}

func TestQuery_printsTable(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	mock.EXPECT().ListDatabases(gomock.Any(), "prod-team").Return([]api.Database{testDatabase()}, nil)
	mock.EXPECT().RunDatabaseQuery(gomock.Any(), "prod-team", "db-1", "SELECT id, note FROM orders", 0).Return(ordersResult(), nil)

	rt, out := newDeleteRuntime(t, mock, strings.NewReader(""))
	require.NoError(t, db.Query(context.Background(), rt, "prod-db", "  SELECT id, note FROM orders  ", 0, term.OutputTable))
	s := out.String()
	assert.Regexp(t, `id\s+note`, s)
	assert.Regexp(t, `12650\s+paid`, s)
	assert.Regexp(t, `12649\s+NULL`, s)
	assert.NotContains(t, s, "more exist")
}

func TestQuery_noRowsStillShowsColumns(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	mock.EXPECT().ListDatabases(gomock.Any(), "prod-team").Return([]api.Database{testDatabase()}, nil)
	mock.EXPECT().RunDatabaseQuery(gomock.Any(), "prod-team", "db-1", gomock.Any(), 0).Return(api.DatabaseQueryResult{
		Columns: []api.DatabaseQueryColumn{{Name: "id", Type: "int8"}}, Rows: [][]*string{},
	}, nil)

	rt, out := newDeleteRuntime(t, mock, strings.NewReader(""))
	require.NoError(t, db.Query(context.Background(), rt, "prod-db", "SELECT id FROM orders WHERE false", 0, term.OutputTable))
	assert.Contains(t, out.String(), "id")
}

func TestQuery_truncatedResultSaysSo(t *testing.T) {
	res := ordersResult()
	res.Truncated = true
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	mock.EXPECT().ListDatabases(gomock.Any(), "prod-team").Return([]api.Database{testDatabase()}, nil)
	mock.EXPECT().RunDatabaseQuery(gomock.Any(), "prod-team", "db-1", gomock.Any(), 0).Return(res, nil)

	rt, out := newDeleteRuntime(t, mock, strings.NewReader(""))
	require.NoError(t, db.Query(context.Background(), rt, "prod-db", "SELECT * FROM orders", 0, term.OutputTable))
	assert.Contains(t, out.String(), "Showing 2 rows; more exist. Narrow the query")
}

func TestQuery_longValuesAndLineBreaksStayInOneLine(t *testing.T) {
	long := strings.Repeat("x", 200)
	res := api.DatabaseQueryResult{
		Columns:  []api.DatabaseQueryColumn{{Name: "v", Type: "text"}},
		Rows:     [][]*string{{strp("line one\nline two")}, {strp(long)}},
		RowCount: 2,
	}
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	mock.EXPECT().ListDatabases(gomock.Any(), "prod-team").Return([]api.Database{testDatabase()}, nil)
	mock.EXPECT().RunDatabaseQuery(gomock.Any(), "prod-team", "db-1", gomock.Any(), 0).Return(res, nil)

	rt, out := newDeleteRuntime(t, mock, strings.NewReader(""))
	require.NoError(t, db.Query(context.Background(), rt, "prod-db", "SELECT v FROM t", 0, term.OutputTable))
	s := out.String()
	assert.Contains(t, s, `line one\nline two`)
	assert.NotContains(t, s, long)
	assert.Contains(t, s, strings.Repeat("x", 59)+"…")
}

func TestQuery_jsonKeepsRawResult(t *testing.T) {
	long := strings.Repeat("y", 200)
	res := ordersResult()
	res.Rows = append(res.Rows, []*string{strp("1"), strp(long)})
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	mock.EXPECT().ListDatabases(gomock.Any(), "prod-team").Return([]api.Database{testDatabase()}, nil)
	mock.EXPECT().RunDatabaseQuery(gomock.Any(), "prod-team", "db-1", gomock.Any(), 0).Return(res, nil)

	rt, out := newDeleteRuntime(t, mock, strings.NewReader(""))
	require.NoError(t, db.Query(context.Background(), rt, "prod-db", "SELECT * FROM orders", 0, term.OutputJSON))
	var got api.DatabaseQueryResult
	require.NoError(t, json.Unmarshal(out.Bytes(), &got))
	require.Len(t, got.Rows, 3)
	assert.Nil(t, got.Rows[1][1])
	assert.Equal(t, long, *got.Rows[2][1])
	assert.Equal(t, "SELECT 2", got.Command)
}

func TestQuery_noColumnsPrintsCommand(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	mock.EXPECT().ListDatabases(gomock.Any(), "prod-team").Return([]api.Database{testDatabase()}, nil).Times(2)
	gomock.InOrder(
		mock.EXPECT().RunDatabaseQuery(gomock.Any(), "prod-team", "db-1", gomock.Any(), 0).Return(api.DatabaseQueryResult{Command: "SET"}, nil),
		mock.EXPECT().RunDatabaseQuery(gomock.Any(), "prod-team", "db-1", gomock.Any(), 0).Return(api.DatabaseQueryResult{}, nil),
	)

	rt, out := newDeleteRuntime(t, mock, strings.NewReader(""))
	require.NoError(t, db.Query(context.Background(), rt, "prod-db", "SHOW x", 0, term.OutputTable))
	assert.Equal(t, "SET\n", out.String())

	out.Reset()
	require.NoError(t, db.Query(context.Background(), rt, "prod-db", "SHOW x", 0, term.OutputTable))
	assert.Contains(t, out.String(), "returned no columns")
}

func TestQuery_redisDatabaseIsPassedThrough(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	mock.EXPECT().ListDatabases(gomock.Any(), "prod-team").Return([]api.Database{testDatabase()}, nil)
	mock.EXPECT().RunDatabaseQuery(gomock.Any(), "prod-team", "db-1", "GET greeting", 3).Return(api.DatabaseQueryResult{
		Columns: []api.DatabaseQueryColumn{{Name: "value"}}, Rows: [][]*string{{strp("hello")}}, RowCount: 1,
	}, nil)

	rt, out := newDeleteRuntime(t, mock, strings.NewReader(""))
	require.NoError(t, db.Query(context.Background(), rt, "prod-db", "GET greeting", 3, term.OutputTable))
	assert.Contains(t, out.String(), "hello")
}

func TestQuery_rejectsBadInputBeforeAnyRequest(t *testing.T) {
	cases := map[string]struct {
		statement string
		redisDB   int
	}{
		"empty":             {statement: "   "},
		"too long":          {statement: strings.Repeat("a", 64*1024+1)},
		"redis db too big":  {statement: "PING", redisDB: 16},
		"redis db negative": {statement: "PING", redisDB: -1},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			mock := mocks.NewMockClientAPI(gomock.NewController(t)) // no calls expected
			rt, _ := newDeleteRuntime(t, mock, strings.NewReader(""))
			err := db.Query(context.Background(), rt, "prod-db", tc.statement, tc.redisDB, term.OutputTable)
			var usage *config.UsageError
			assert.ErrorAs(t, err, &usage)
		})
	}
}

func TestQuery_unknownDatabase(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	mock.EXPECT().ListDatabases(gomock.Any(), "prod-team").Return([]api.Database{testDatabase()}, nil)

	rt, _ := newDeleteRuntime(t, mock, strings.NewReader(""))
	err := db.Query(context.Background(), rt, "nope", "SELECT 1", 0, term.OutputTable)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `database "nope" not found`)
}

func TestQuery_apiErrorNamesTheDatabase(t *testing.T) {
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	mock.EXPECT().ListDatabases(gomock.Any(), "prod-team").Return([]api.Database{testDatabase()}, nil)
	mock.EXPECT().RunDatabaseQuery(gomock.Any(), "prod-team", "db-1", gomock.Any(), 0).
		Return(api.DatabaseQueryResult{}, errors.New("the data viewer is read-only: DELETE is not allowed"))

	rt, out := newDeleteRuntime(t, mock, strings.NewReader(""))
	err := db.Query(context.Background(), rt, "prod-db", "DELETE FROM orders", 0, term.OutputTable)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "query prod-db")
	assert.Contains(t, err.Error(), "the data viewer is read-only")
	assert.NotContains(t, out.String(), "rows")
}
