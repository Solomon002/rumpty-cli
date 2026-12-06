package api

import "context"

// DatabasePlan is a size a managed database can run on.
type DatabasePlan struct {
	UID               string `json:"uid,omitempty"`
	Name              string `json:"name"`
	Slug              string `json:"slug"`
	Product           string `json:"product"`
	Engine            string `json:"engine,omitempty"`
	ZoneSlug          string `json:"zone_slug"`
	VCPU              int    `json:"vcpu"`
	MemoryMiB         int    `json:"memory_mib"`
	IncludedDiskGiB   int    `json:"included_disk_gib"`
	MonthlyPriceCents int64  `json:"monthly_price_cents"`
	HourlyPriceMicros int64  `json:"hourly_price_micros"`
	Currency          string `json:"currency"`
	Available         bool   `json:"available"`
}

// ListDatabasePlans returns the database plans that are available, cheapest
// first. The endpoint is public.
func (c *Client) ListDatabasePlans(ctx context.Context) ([]DatabasePlan, error) {
	data := []DatabasePlan{}
	if err := c.get(ctx, "/v1/databases/plans", &data); err != nil {
		return nil, err
	}
	return data, nil
}

// ResizeDatabase queues moving a database to another plan of the same
// engine. The database restarts, and billing switches to the new plan's rate
// straight away.
func (c *Client) ResizeDatabase(ctx context.Context, workspace, uid, planSlug, idempotency string) (DatabaseOperationResult, error) {
	req := struct {
		PlanSlug string `json:"plan_slug"`
	}{PlanSlug: planSlug}
	var data DatabaseOperationResult
	err := c.post(ctx, dbPath(uid)+"/resize", req, &data, workspaceRequestOptions(workspace, idempotency))
	return data, err
}
