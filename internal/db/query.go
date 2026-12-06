package db

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/cloverworks-hq/rumpty-cli/internal/app"
	"github.com/cloverworks-hq/rumpty-cli/internal/config"
	"github.com/cloverworks-hq/rumpty-cli/internal/term"
)

const (
	// maxStatementBytes is the longest statement the API accepts.
	maxStatementBytes = 64 * 1024
	// maxCellWidth keeps one long value from making the table unreadable.
	// JSON output always has the full value.
	maxCellWidth = 60
)

// Query runs one read-only statement (a Redis command line for Redis) against
// a database and prints the result as a table or JSON. redisDB picks the
// Redis logical database, 0 to 15, and is ignored by SQL engines.
func Query(ctx context.Context, rt *app.Runtime, ref, statement string, redisDB int, format term.OutputFormat) error {
	statement = strings.TrimSpace(statement)
	if statement == "" {
		return config.NewUsageError("the query is empty")
	}
	if len(statement) > maxStatementBytes {
		return config.NewUsageError("the query is %d bytes; the most allowed is %d", len(statement), maxStatementBytes)
	}
	if redisDB < 0 || redisDB > 15 {
		return config.NewUsageError("--redis-db must be between 0 and 15")
	}

	spin := term.StartLoading(rt.ErrOut(), "Running query on "+ref)
	defer spin.Stop()
	target, err := Find(ctx, rt, ref)
	if err != nil {
		return err
	}
	result, err := rt.API().RunDatabaseQuery(ctx, strings.TrimSpace(rt.Config.Workspace), target.UID, statement, redisDB)
	spin.Stop()
	if err != nil {
		return fmt.Errorf("query %s: %w", target.Slug, err)
	}

	w := rt.Streams.Out
	if format == term.OutputJSON {
		return term.WriteJSON(w, result)
	}

	if len(result.Columns) == 0 {
		if result.Command != "" {
			fmt.Fprintln(w, result.Command)
		} else {
			fmt.Fprintln(w, "The query ran and returned no columns.")
		}
		return nil
	}

	headers := make([]string, len(result.Columns))
	for i := range result.Columns {
		headers[i] = result.Columns[i].Name
	}
	table := term.NewTable(w, headers...)
	for _, row := range result.Rows {
		cells := make([]string, len(row))
		for i, cell := range row {
			if cell == nil {
				cells[i] = term.Muted(w, "NULL")
				continue
			}
			cells[i] = cellText(*cell)
		}
		table.Row(cells...)
	}
	if err := table.Render(); err != nil {
		return err
	}
	term.Summary(w, term.Plural(result.RowCount, "row", "rows"), fmt.Sprintf("%d ms", result.DurationMS))
	if result.Truncated {
		// On stderr, and always shown, so a script reading stdout still sees it.
		fmt.Fprintf(rt.ErrOut(), "Showing %s; more exist. Narrow the query, for example with LIMIT or a WHERE clause.\n",
			term.Plural(result.RowCount, "row", "rows"))
	}
	return nil
}

// cellText makes a value safe to show in one table cell: line breaks are
// written as \n, and a long value is cut with an ellipsis.
func cellText(v string) string {
	v = strings.NewReplacer("\r\n", `\n`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(v)
	if utf8.RuneCountInString(v) <= maxCellWidth {
		return v
	}
	runes := []rune(v)
	return string(runes[:maxCellWidth-1]) + "…"
}
