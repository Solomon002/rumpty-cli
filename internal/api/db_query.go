package api

import "context"

// DatabaseQueryColumn is one column of a query result.
type DatabaseQueryColumn struct {
	Name string `json:"name"`
	// Type is the engine's type name, such as int4 or text. It is empty for Redis.
	Type string `json:"type"`
}

// DatabaseQueryResult is the result of a read-only query. Every cell is a
// string, and a nil cell is SQL NULL.
type DatabaseQueryResult struct {
	Columns    []DatabaseQueryColumn `json:"columns"`
	Rows       [][]*string           `json:"rows"`
	RowCount   int                   `json:"row_count"`
	Truncated  bool                  `json:"truncated"`
	Command    string                `json:"command,omitempty"`
	DurationMS int                   `json:"duration_ms"`
}

// RunDatabaseQuery runs one read-only statement (or one Redis command line)
// against a database. redisDB picks the Redis logical database and is ignored
// by SQL engines. It needs the secrets read permission.
func (c *Client) RunDatabaseQuery(ctx context.Context, workspace, dbUID, statement string, redisDB int) (DatabaseQueryResult, error) {
	req := struct {
		SQL string `json:"sql"`
		DB  int    `json:"db"`
	}{SQL: statement, DB: redisDB}
	var data DatabaseQueryResult
	if err := c.post(ctx, dbPath(dbUID)+"/data/query", req, &data, workspaceRequestOptions(workspace, "")); err != nil {
		return DatabaseQueryResult{}, err
	}
	if data.Columns == nil {
		data.Columns = []DatabaseQueryColumn{}
	}
	if data.Rows == nil {
		data.Rows = [][]*string{}
	}
	return data, nil
}
