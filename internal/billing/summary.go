package billing

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/cloverworks-hq/rumpty-cli/internal/api"
	"github.com/cloverworks-hq/rumpty-cli/internal/app"
	"github.com/cloverworks-hq/rumpty-cli/internal/term"
)

// Overview is the JSON shape of `rumpty billing`.
type Overview struct {
	Wallet  api.Wallet         `json:"wallet"`
	Summary api.BillingSummary `json:"summary"`
}

// Show prints the wallet balance and this billing cycle's usage and charges.
func Show(ctx context.Context, rt *app.Runtime, format term.OutputFormat) error {
	spin := term.StartLoading(rt.ErrOut(), "Loading billing")
	defer spin.Stop()
	wallet, err := rt.API().GetWallet(ctx)
	if err != nil {
		return err
	}
	summary, err := rt.API().GetBillingSummary(ctx)
	if err != nil {
		return err
	}
	spin.Stop()

	w := rt.Streams.Out
	if format == term.OutputJSON {
		return term.WriteJSON(w, Overview{Wallet: wallet, Summary: summary})
	}

	field := func(label, value string) {
		fmt.Fprintf(w, "%-16s%s\n", label+":", value)
	}
	field("Balance", fmt.Sprintf("%s %.2f", wallet.DisplayCurrency, float64(wallet.DisplayBalanceMinor)/100))
	field("Billing cycle", cycleText(&summary.CurrentCycle))
	field("Charges so far", money(summary.TotalAmountMicros, &summary))
	field("Current rate", rateText(&summary))

	if len(summary.CurrentResources) > 0 {
		fmt.Fprintln(w)
		table := term.NewTable(w, "BILLABLE NOW", "PLAN", "COUNT", "HOURLY", "MONTHLY")
		for i := range summary.CurrentResources {
			c := &summary.CurrentResources[i]
			name := c.PlanName
			if name == "" {
				name = c.PlanSlug
			}
			table.Row(c.ResourceType, name, fmt.Sprint(c.ResourceCount),
				hourlyMoney(c.HourlyAmountMicros, &summary), money(c.MonthlyAmountCents*10_000, &summary))
		}
		if err := table.Render(); err != nil {
			return err
		}
	}

	if len(summary.Breakdown) > 0 {
		fmt.Fprintln(w)
		table := term.NewTable(w, "THIS CYCLE", "METRIC", "USAGE", "CHARGED")
		for i := range summary.Breakdown {
			b := &summary.Breakdown[i]
			table.Row(b.ResourceType, b.Metric, quantity(b.Quantity)+" "+b.Unit, money(b.AmountMicros, &summary))
		}
		if err := table.Render(); err != nil {
			return err
		}
	}

	if len(summary.FreeAllowances) > 0 {
		fmt.Fprintln(w)
		table := term.NewTable(w, "FREE ALLOWANCE", "PLAN", "USED", "INCLUDED", "REMAINING")
		for i := range summary.FreeAllowances {
			a := &summary.FreeAllowances[i]
			table.Row(a.ResourceType, a.PlanName, fmt.Sprint(a.Used), fmt.Sprint(a.Included), fmt.Sprint(a.Remaining))
		}
		if err := table.Render(); err != nil {
			return err
		}
	}
	return nil
}

func cycleText(c *api.BillingCycle) string {
	start, errStart := time.Parse(time.RFC3339, c.StartsAt)
	end, errEnd := time.Parse(time.RFC3339, c.EndsAt)
	if errStart != nil || errEnd != nil {
		return "-"
	}
	return start.Format("Jan 2") + " to " + end.Format("Jan 2")
}

// rateText shows what everything billable right now costs per hour and month.
func rateText(s *api.BillingSummary) string {
	if s.CurrentResourceCount == 0 {
		return "nothing billable right now"
	}
	return fmt.Sprintf("%s/hour, %s/month (%s)",
		hourlyMoney(s.CurrentHourlyAmountMicros, s),
		money(s.CurrentMonthlyAmountCents*10_000, s),
		term.Plural(s.CurrentResourceCount, "resource", "resources"))
}

// money formats an amount held in micros of the base currency (USD) in the
// currency to display. Small hourly rates keep four decimals, anything above
// a cent keeps two.
func money(micros int64, s *api.BillingSummary) string {
	rate := s.ExchangeRate
	if rate == 0 {
		rate = 1
	}
	major := float64(micros) / 1e6 * rate
	if major != 0 && math.Abs(major) < 0.01 {
		return fmt.Sprintf("%s %.4f", s.DisplayCurrency, major)
	}
	return fmt.Sprintf("%s %.2f", s.DisplayCurrency, major)
}

// hourlyMoney formats an hourly rate. Rates are a fraction of a cent, so they
// always keep four decimals.
func hourlyMoney(micros int64, s *api.BillingSummary) string {
	rate := s.ExchangeRate
	if rate == 0 {
		rate = 1
	}
	return fmt.Sprintf("%s %.4f", s.DisplayCurrency, float64(micros)/1e6*rate)
}

// quantity formats a usage amount. A small amount such as 0.0006 gb_month
// keeps four decimals instead of rounding to 0.00.
func quantity(q float64) string {
	if q != 0 && math.Abs(q) < 0.01 {
		return fmt.Sprintf("%.4f", q)
	}
	return fmt.Sprintf("%.2f", q)
}
