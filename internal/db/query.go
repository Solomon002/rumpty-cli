package db

import (
	"context"
	"fmt"
	"strings"
	"unicode"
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
			fmt.Fprintln(w, escapeControls(result.Command))
		} else {
			fmt.Fprintln(w, "The query ran and returned no columns.")
		}
		return nil
	}

	headers := make([]string, len(result.Columns))
	for i := range result.Columns {
		headers[i] = escapeControls(result.Columns[i].Name)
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

// escapeRune is how one character of database text is shown. Database values
// often come from an app's users, so a value must never be able to change the
// terminal (colours, a beep, moving the cursor) or to hide or fake other
// output. Line breaks and tabs are written as \n, \r and \t. Every other
// control character, such as ESC, BEL, DEL and the C1 range, is written as
// \xNN. The characters that reorder text or break lines (right-to-left
// overrides and the line and paragraph separators) are written as \uNNNN.
func escapeRune(r rune) string {
	switch r {
	case '\n':
		return `\n`
	case '\r':
		return `\r`
	case '\t':
		return `\t`
	}
	switch {
	case unicode.IsControl(r):
		return fmt.Sprintf(`\x%02x`, r)
	case isTextDirectionOrBreak(r):
		return fmt.Sprintf(`\u%04x`, r)
	}
	return string(r)
}

// isTextDirectionOrBreak reports whether r changes how the text around it is
// laid out: the Unicode bidirectional marks and overrides, and the line and
// paragraph separators.
func isTextDirectionOrBreak(r rune) bool {
	switch {
	case r == 0x061C, r == 0x200E, r == 0x200F: // Arabic letter mark, left-to-right and right-to-left marks
		return true
	case r >= 0x202A && r <= 0x202E: // embeddings and overrides
		return true
	case r >= 0x2066 && r <= 0x2069: // isolates
		return true
	case r == 0x2028, r == 0x2029: // line and paragraph separators
		return true
	}
	return false
}

// escaped splits v into one piece per character, each already made safe.
// A piece is longer than one character when it is an escape such as \x1b.
func escaped(v string) []string {
	pieces := make([]string, 0, len(v))
	for _, r := range v {
		pieces = append(pieces, escapeRune(r))
	}
	return pieces
}

// escapeControls makes text from the database safe to print, without
// shortening it. Use it for column names and the command tag.
func escapeControls(v string) string {
	return strings.Join(escaped(v), "")
}

// cellText makes a value safe to show in one table cell and cuts a long one
// with an ellipsis. An escape such as \x1b is never cut in half.
func cellText(v string) string {
	pieces := escaped(v)
	total := 0
	for _, p := range pieces {
		total += utf8.RuneCountInString(p)
	}
	if total <= maxCellWidth {
		return strings.Join(pieces, "")
	}
	var b strings.Builder
	width := 0
	for _, p := range pieces {
		w := utf8.RuneCountInString(p)
		if width+w > maxCellWidth-1 {
			break
		}
		b.WriteString(p)
		width += w
	}
	return b.String() + "…"
}
