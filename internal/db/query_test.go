package db_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode"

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

// queryOutput runs a query that returns res and gives back what was printed.
func queryOutput(t *testing.T, res *api.DatabaseQueryResult, format term.OutputFormat) string {
	t.Helper()
	mock := mocks.NewMockClientAPI(gomock.NewController(t))
	mock.EXPECT().ListDatabases(gomock.Any(), "prod-team").Return([]api.Database{testDatabase()}, nil)
	mock.EXPECT().RunDatabaseQuery(gomock.Any(), "prod-team", "db-1", gomock.Any(), 0).Return(*res, nil)

	rt, out := newDeleteRuntime(t, mock, strings.NewReader(""))
	require.NoError(t, db.Query(context.Background(), rt, "prod-db", "SELECT 1", 0, format))
	return out.String()
}

// requireNothingThatCanChangeTheTerminal fails if s holds any control
// character other than the line breaks between rows, or any character that
// reorders text.
func requireNothingThatCanChangeTheTerminal(t *testing.T, s string) {
	t.Helper()
	for _, r := range s {
		if r == '\n' {
			continue
		}
		require.Falsef(t, unicode.IsControl(r), "output has the control character %U: %q", r, s)
		require.Falsef(t, (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x2028 || r == 0x2029,
			"output has the text direction character %U: %q", r, s)
	}
}

func oneCell(value string) *api.DatabaseQueryResult {
	return &api.DatabaseQueryResult{
		Columns:  []api.DatabaseQueryColumn{{Name: "v", Type: "text"}},
		Rows:     [][]*string{{strp(value)}},
		RowCount: 1,
	}
}

func TestQuery_colourAndBeepInAValueAreShownNotObeyed(t *testing.T) {
	// SELECT E'safe\x1b[31mRED\x1b[0m\x07end' AS v
	s := queryOutput(t, oneCell("safe\x1b[31mRED\x1b[0m\x07end"), term.OutputTable)
	assert.Contains(t, s, `safe\x1b[31mRED\x1b[0m\x07end`)
	requireNothingThatCanChangeTheTerminal(t, s)
}

func TestQuery_otherControlCharactersAreEscaped(t *testing.T) {
	cases := map[string]string{
		"nul":                  "a\x00b",
		"backspace":            "a\x08b",
		"form feed":            "a\x0cb",
		"vertical tab":         "a\x0bb",
		"delete":               "a\x7fb",
		"c1 control sequence":  "a\u009bb", // CSI, which some terminals obey in UTF-8
		"c1 next line":         "a\u0085b",
		"carriage return":      "a\rb",
		"tab":                  "a\tb",
		"line feed":            "a\nb",
		"carriage return+feed": "a\r\nb",
	}
	want := map[string]string{
		"nul":                  `a\x00b`,
		"backspace":            `a\x08b`,
		"form feed":            `a\x0cb`,
		"vertical tab":         `a\x0bb`,
		"delete":               `a\x7fb`,
		"c1 control sequence":  `a\x9bb`,
		"c1 next line":         `a\x85b`,
		"carriage return":      `a\rb`,
		"tab":                  `a\tb`,
		"line feed":            `a\nb`,
		"carriage return+feed": `a\r\nb`,
	}
	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			s := queryOutput(t, oneCell(value), term.OutputTable)
			assert.Contains(t, s, want[name])
			requireNothingThatCanChangeTheTerminal(t, s)
		})
	}
}

func TestQuery_textDirectionAndLineSeparatorsAreEscaped(t *testing.T) {
	// Built from code points so the source has no invisible characters:
	// right-to-left override, left-to-right isolate, line separator and
	// right-to-left mark.
	value := "abc" + string(rune(0x202e)) + "def" + string(rune(0x2066)) + "g" + string(rune(0x2028)) + "h" + string(rune(0x200f)) + "i"
	s := queryOutput(t, oneCell(value), term.OutputTable)
	assert.Contains(t, s, "abc"+`\`+"u202edef"+`\`+"u2066g"+`\`+"u2028h"+`\`+"u200fi")
	requireNothingThatCanChangeTheTerminal(t, s)
}

func TestQuery_columnNamesAndCommandTagAreEscapedToo(t *testing.T) {
	res := &api.DatabaseQueryResult{
		Columns:  []api.DatabaseQueryColumn{{Name: "id\x1b[31m", Type: "int4"}, {Name: "n\x07ame", Type: "text"}},
		Rows:     [][]*string{{strp("1"), strp("x")}},
		RowCount: 1,
	}
	s := queryOutput(t, res, term.OutputTable)
	assert.Contains(t, s, `id\x1b[31m`)
	assert.Contains(t, s, `n\x07ame`)
	requireNothingThatCanChangeTheTerminal(t, s)

	tag := queryOutput(t, &api.DatabaseQueryResult{Command: "SET\x1b[2J\x07"}, term.OutputTable)
	assert.Equal(t, "SET\\x1b[2J\\x07\n", tag)
}

func TestQuery_anEscapeIsNeverCutInHalfWhenAValueIsShortened(t *testing.T) {
	// 57 letters leave room for 2 more characters, so the 4-character \x1b
	// must be dropped whole rather than shown as \x.
	s := queryOutput(t, oneCell(strings.Repeat("x", 57)+"\x1b[31mtail"), term.OutputTable)
	assert.Contains(t, s, strings.Repeat("x", 57)+"…")
	assert.NotContains(t, s, `\x`)
	requireNothingThatCanChangeTheTerminal(t, s)

	// A value made only of escapes is shortened on whole escapes too.
	s = queryOutput(t, oneCell(strings.Repeat("\x1b", 100)), term.OutputTable)
	assert.Contains(t, s, strings.Repeat(`\x1b`, 14)+"…")
	assert.NotContains(t, s, strings.Repeat(`\x1b`, 15))
	requireNothingThatCanChangeTheTerminal(t, s)
}

func TestQuery_ordinaryTextIsLeftAlone(t *testing.T) {
	// A family emoji is joined with zero-width joiners, which must survive.
	zwj := string(rune(0x200d))
	value := "héllo 日本語 😀 👨" + zwj + "👩" + zwj + "👧 — “quoted” ñ"
	s := queryOutput(t, oneCell(value), term.OutputTable)
	assert.Contains(t, s, value)
}

func TestQuery_jsonKeepsControlCharactersInTheData(t *testing.T) {
	value := "safe\x1b[31mRED\x1b[0m\x07end"
	res := oneCell(value)
	res.Columns[0].Name = "v\x1b"
	res.Command = "SELECT\x07"
	s := queryOutput(t, res, term.OutputJSON)

	// JSON writes the characters as \u001b, so the output itself is safe,
	// and a script decoding it gets back exactly what the database sent.
	requireNothingThatCanChangeTheTerminal(t, s)
	var got api.DatabaseQueryResult
	require.NoError(t, json.Unmarshal([]byte(s), &got))
	assert.Equal(t, value, *got.Rows[0][0])
	assert.Equal(t, "v\x1b", got.Columns[0].Name)
	assert.Equal(t, "SELECT\x07", got.Command)
}
