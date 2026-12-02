# Implement: Monthly-wise Collection Report

## Current Report Rules

The implementations in `backend/handlers/report.go` and
`backend/handlers/collection_reports.go` are authoritative. The
handoff sample below predates the following corrections and should not be
copied verbatim without them:

- From/To selects cohorts by mandate start month, not payment dates. Each
	selected cohort includes the full schedule and all dated successful payments.
- All payment columns use the shared business window, regardless of mandate
	start day or frequency: June means June 19 through July 18 inclusive;
	July means July 19 through August 18 inclusive. The boundary is midnight
	on the 19th. Payments are never reassigned to match a mandate's start day.
- Mandate start dates determine cohort grouping and the installment schedule,
	not payment-month assignment. Start days of 29, 30, or 31 clamp to the last
	valid day in shorter months when generating monthly installment dates.
- Scheduled dues respect the configured interval and monthly, weekly, or daily
	frequency, stop at the mandate end date, and cap the final installment at
	the remaining scheduled amount. The shared business window also applies to
	weekly/daily payments.
- Payments after the schedule ends remain visible in additional columns and
	count toward Total Paid and Balance. These columns add no scheduled dues.
- Only payments with status `Successful` count as collections, consistent
	with customer-report totals. Later collections settle earlier shortfalls.
- Cancelled mandates retain their payment history but have no collectible
	monthly outstanding or balance. Any month with a positive payment shows a
	checkmark, including partial payments; months without payments stay unmarked.
	This partial-payment checkmark rule applies only to cancelled mandates.
	Collections continue to settle installments oldest first. Their effective Total Amount equals Total
	Paid, following the existing write-off policy. Cancelled mandates without
	collections remain excluded. No cancellation date is inferred from
	`updated_at`.
- Database query or scan failures return an error instead of partial totals.

Regression checks: `cd backend && go test ./handlers -run TestMonthlyCollection`.

## Collection Exceptions And Period Summary

Both new reports require `reports.read` and enforce branch access on the server.
They accept `month=YYYY-MM` and an optional `as_of=YYYY-MM-DD` within that
month's collection window. Defaults use the current business month and date
in Tanzania. A running cycle is marked "In progress", not a closed-month
failure. Future cutoffs are rejected.

### Period Collection Summary

Page: `frontend/reports-period-collection.html`.
Endpoint: `GET /api/reports/period-collection`.

- Only mandates starting on or before the selected calendar month qualify.
	A June report excludes July-starting mandates and July installments, even
	when July 1-18 falls within its receipt window.
- Opening arrears are earlier scheduled installments less successful payments
	received before the window opens, with a minimum of zero.
- Scheduled This Month is the selected month's installment total reduced by
	amounts previously deducted above earlier scheduled installments. The
	calculation uses successful-payment history; it is not a separate report
	column. There are no separate Prepaid or Current Due amounts.
- Both expected figures are shown at once: Scheduled This Month (net) is
	expected without arrears; Expected Including Arrears is opening arrears plus
	that scheduled amount.
- The Period Collection page has an "Include opening arrears in expected
	amounts in performance totals" checkbox, enabled by default. When unchecked,
	applied, remaining, and collection-rate figures use this month's scheduled
	installment only. Both expected figures remain visible and are included in
	Excel export regardless of the checkbox.
- Received is successful cash received within the business window through
	the cutoff. This cash total includes payments for all mandate statuses and
	is grouped by mandate status, matching the Dashboard's successful-payment
	date-range KPI. Consequently, completed/cancelled/pending mandates can
	contribute to cash received but never add expected dues. Allocate the
	eligible Active-mandate receipts to opening arrears first, then current due.
- Collected is the amount applied to these eligible obligations. Amounts
	received above the current obligations remain in successful-payment history
	and reduce a later month's scheduled amount. No separate advance or prepaid
	column is shown.
- Remaining is expected minus collected. All money values use two-decimal
	precision. Mandate-row totals reflect branch and search filters; the
	all-status cash-received reconciliation reflects the selected branch and is
	independent of customer text search, like the Dashboard KPI.

### Collection Exceptions

Page: `frontend/reports-collection-exceptions.html`.
Endpoint: `GET /api/reports/collection-exceptions`.

- Shows selected-month obligations incomplete at the cutoff, with customer,
	account number, branch, and mandate ID.
- Opening Arrears plus Installment Due equals Total to Collect (after any
	prepayment). Cash Received is the actual successful cash in the business
	window. Applied to Arrears and Applied to Installment show its allocation.
	Shortfall at Cutoff is Total to Collect minus cash received, not merely the
	shortfall on the current installment.
- A customer may receive more than the installment amount because some cash
	settles arrears first. This is not an over-deduction: the combined expected
	amount and allocation columns show where the payment went.
- Not deducted identifies incomplete installments with neither applied funds
	nor receipts. Partial/incomplete identifies other installment shortfalls.
- Repeated partial means at least two consecutive due cycles with positive
	receipts below the installment amount and an incomplete installment.
	Incomplete Cycles counts consecutive incomplete installments at their own
	cycle cutoffs, including cycles without receipts.
- Historical shortfalls are frozen at each cycle's close. Payments made later
	do not erase them. Completed On, Paid Late, and Still Outstanding show
	subsequent settlement through today; they are distinct from cutoff values.
- Current cancelled and liquidated mandates are excluded from both reports'
	collectible targets. The schema has no authoritative cancellation-date
	history, so these reports cannot reconstruct historical write-offs or
	previous versions of a modified schedule; current mandate status and
	schedule are used. `updated_at` is not treated as a cancellation date.
- Only mandates whose current status is `Active` create expected dues or
	exception rows. Completed, cancelled, liquidated, rejected, and waiting
	approval mandates do not. Their successful payments remain included only in
	the Period Collection cash-received-by-status reconciliation.
- Shortfalls below TZS 1 are treated as immaterial and omitted from exception
	rows and remaining-balance totals; they do not accumulate into a later
	shortfall.

Both pages support branch/search filtering, pagination, refresh, and Excel
export. Both tables and exports include an S/N column. Account numbers remain
text, preserving leading zeros.

Backend checks: `cd backend && go test ./... && go vet ./...`.
Browser smoke tests with sample responses: install Playwright in the test
environment, install its Chromium runtime, run the frontend preview, then
run `cd frontend && node scripts/test-collection-reports.mjs`. When Playwright
is installed outside the project, set `PLAYWRIGHT_MODULE` to its absolute
`index.mjs` path. `REPORT_TEST_URL` defaults to `http://localhost:5173`.

---

This is a hand-off spec for an agent working in a **sibling repo** that is almost
identical to this one but is missing the Monthly Collection report. Follow it
end-to-end. The feature is a Go (chi router + `database/sql` MySQL) backend
endpoint plus a React (Vite multi-page + Tailwind) frontend page.

The report groups active mandates into **cohorts by loan start month**. Each
cohort is one table; each row is one customer's full installment schedule with
per-month **Paid** and **Outstanding (Out)** columns, plus Total Paid / Total
Amount / Balance.

---

## 0. Prerequisites — verify the other repo matches these assumptions

Before writing code, confirm the target repo has these (names may differ
slightly — adapt, don't assume):

- **Tables**: `mandates`, `customers`, `branches`, `payments`.
  - `mandates`: `id, customer_id, total_amount, installment_amount, start_date,
    end_date, frequency, frequency_type, status, updated_at, created_at`.
  - `customers`: `id, first_name, middle_name, surname, check_number,
    branch_id, phone_number, account_number`.
  - `branches`: `id, branch_name`.
  - `payments`: `id, mandate_id, amount, payment_date, status`.
- **Branch scoping helper**: a function like
  `getUserBranchScope(db, userID) (hasAllBranches bool, branchIDs []int, err error)`
  and a placeholder helper `inClausePlaceholders(n int) string` that returns
  `?, ?, ?` style placeholders. (Both already exist in this repo's
  `backend/handlers`.)
- **Auth middleware** that injects the user id into request context under a key
  (here `UserIDKey`) and a permission middleware
  `RequirePermission("reports.read")`.
- **Frontend**: Vite config that auto-globs every `*.html` at the project root as
  a separate entry, a `navigation.js` page<->path map, an `App.jsx` page switch,
  a `Sidebar.jsx` Reports submenu, an `api.js` with `getAuthHeaders` /
  `handleResponse` / `API_BASE_URL`, and an `AppContext` exposing
  `{ authToken, user }`.

If any of these are absent, create the equivalent first.

---

## 1. Backend — add the handler

File: `backend/handlers/report.go` (append to the existing `ReportHandler`).

### 1a. Response types

```go
type MonthlyCollectionMonth struct {
	Month       string  `json:"month"`        // "2006-01"
	Expected    float64 `json:"expected"`
	Paid        float64 `json:"paid"`
	Outstanding float64 `json:"outstanding"`
	HasPaid     bool    `json:"has_paid"`
}

type MonthlyCollectionRow struct {
	MandateID         int                      `json:"mandate_id"`
	CustomerID        int                      `json:"customer_id"`
	CustomerName      string                   `json:"customer_name"`
	CheckNumber       string                   `json:"check_number"`
	BranchName        string                   `json:"branch_name"`
	LoanID            string                   `json:"loan_id"`
	InstallmentAmount float64                  `json:"installment_amount"`
	TotalAmount       float64                  `json:"total_amount"`
	StartDate         string                   `json:"start_date"`
	EndDate           string                   `json:"end_date"`
	FrequencyType     string                   `json:"frequency_type"`
	Frequency         int                      `json:"frequency"`
	Status            string                   `json:"status"`
	Months            []MonthlyCollectionMonth `json:"months"`
}

type MonthlyCollectionCohort struct {
	Month       string                 `json:"month"`         // cohort = loan start month
	MaxMonths   int                    `json:"max_months"`    // longest schedule in cohort
	MonthLabels []string               `json:"month_labels"`  // column headers
	Rows        []MonthlyCollectionRow `json:"rows"`
}
```

### 1b. Handler logic (copy verbatim, adjust column names if needed)

```go
func (h *ReportHandler) MonthlyCollectionReport(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	userIDAny := r.Context().Value(UserIDKey)
	userID, ok := userIDAny.(int)
	if !ok || userID <= 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	hasAllBranches, branchIDs, err := getUserBranchScope(h.DB, userID)
	if err != nil {
		http.Error(w, "failed to resolve branch access", http.StatusForbidden)
		return
	}

	// --- Resolve the cohort window (from/to months), default last 24 months ---
	now := time.Now()
	defaultTo := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	defaultFrom := defaultTo.AddDate(0, -23, 0)
	from := defaultFrom
	to := defaultTo
	if s := strings.TrimSpace(r.URL.Query().Get("from")); s != "" {
		if v, e := time.Parse("2006-01", s); e == nil {
			from = time.Date(v.Year(), v.Month(), 1, 0, 0, 0, 0, time.UTC)
		}
	}
	if s := strings.TrimSpace(r.URL.Query().Get("to")); s != "" {
		if v, e := time.Parse("2006-01", s); e == nil {
			to = time.Date(v.Year(), v.Month(), 1, 0, 0, 0, 0, time.UTC)
		}
	}
	if to.Before(from) {
		to = from
	}
	if to.AddDate(0, -24, 0).After(from) { // clamp window to <= 24 months
		to = from.AddDate(0, 24, 0)
	}

	cohortMonths := make([]string, 0)
	for cur := from; !cur.After(to); cur = cur.AddDate(0, 1, 0) {
		cohortMonths = append(cohortMonths, cur.Format("2006-01"))
	}

	// --- Pull mandates whose start_date falls in the window ---
	query := `
		SELECT m.id, m.customer_id, m.total_amount, m.installment_amount,
			m.start_date, m.end_date, m.frequency, m.frequency_type, m.status, m.updated_at,
			TRIM(CONCAT(c.first_name, ' ', IFNULL(c.middle_name, ''), ' ', c.surname)) AS customer_name,
			c.check_number, IFNULL(b.branch_name, '') AS branch_name
		FROM mandates m
		LEFT JOIN customers c ON m.customer_id = c.id
		LEFT JOIN branches b ON c.branch_id = b.id
		WHERE m.status NOT IN ('Waiting Approval', 'Rejected')
		  AND m.start_date >= ?
		  AND m.start_date < ?
	`
	args := []any{
		from.Format("2006-01-02"),
		to.AddDate(0, 1, 0).Format("2006-01-02"),
	}
	if !hasAllBranches {
		if len(branchIDs) == 0 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"from": from.Format("2006-01"), "to": to.Format("2006-01"),
				"cohorts": []MonthlyCollectionCohort{},
			})
			return
		}
		query += " AND c.branch_id IN (" + inClausePlaceholders(len(branchIDs)) + ")"
		for _, id := range branchIDs {
			args = append(args, id)
		}
	}
	query += " ORDER BY customer_name"

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to fetch mandates"})
		return
	}
	defer rows.Close()

	type mandateRec struct {
		MandateID         int
		CustomerID        int
		TotalAmount       float64
		InstallmentAmount float64
		StartDate         time.Time
		EndDate           time.Time
		Frequency         int
		FrequencyType     string
		Status            string
		UpdatedAt         time.Time
		CustomerName      string
		CheckNumber       string
		BranchName        string
	}

	recs := make([]mandateRec, 0)
	mandateIDs := make([]any, 0)
	for rows.Next() {
		var rec mandateRec
		var customerName, checkNumber, branchName sql.NullString
		if err := rows.Scan(
			&rec.MandateID, &rec.CustomerID, &rec.TotalAmount, &rec.InstallmentAmount,
			&rec.StartDate, &rec.EndDate, &rec.Frequency, &rec.FrequencyType, &rec.Status, &rec.UpdatedAt,
			&customerName, &checkNumber, &branchName,
		); err != nil {
			continue
		}
		if customerName.Valid {
			rec.CustomerName = strings.Join(strings.Fields(customerName.String), " ")
		}
		if checkNumber.Valid {
			rec.CheckNumber = checkNumber.String
		}
		if branchName.Valid {
			rec.BranchName = branchName.String
		}
		recs = append(recs, rec)
		mandateIDs = append(mandateIDs, rec.MandateID)
	}

	// --- Bucket payments by INSTALLMENT CYCLE (not calendar month) ---
	// A payment belongs to installment i if its date is in
	// [start + i months, start + (i+1) months). A mandate starting on the 19th
	// counts 19 Apr ... 18 May as the "April" installment.
	startByMandate := make(map[int]time.Time, len(recs))
	for _, rec := range recs {
		startByMandate[rec.MandateID] = rec.StartDate
	}

	paidByMandateMonth := make(map[int]map[string]float64)
	if len(mandateIDs) > 0 {
		payQuery := `
			SELECT mandate_id, payment_date, amount
			FROM payments
			WHERE payment_date IS NOT NULL
			  AND status NOT IN ('Failed', 'Reversed', 'Cancelled')
			  AND mandate_id IN (` + inClausePlaceholders(len(mandateIDs)) + `)
		`
		pRows, perr := h.DB.Query(payQuery, mandateIDs...)
		if perr == nil {
			defer pRows.Close()
			for pRows.Next() {
				var mid int
				var payDate sql.NullTime
				var amt sql.NullFloat64
				if err := pRows.Scan(&mid, &payDate, &amt); err != nil {
					continue
				}
				if !payDate.Valid {
					continue
				}
				start, ok := startByMandate[mid]
				if !ok {
					continue
				}
				diff := (payDate.Time.Year()-start.Year())*12 + int(payDate.Time.Month()-start.Month())
				if payDate.Time.Day() < start.Day() {
					diff--
				}
				if diff < 0 {
					diff = 0
				}
				bucket := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, diff, 0)
				label := bucket.Format("2006-01")
				if _, ok := paidByMandateMonth[mid]; !ok {
					paidByMandateMonth[mid] = make(map[string]float64)
				}
				paidByMandateMonth[mid][label] += amt.Float64
			}
		}
	}

	// --- Build cohorts ---
	cohortMap := make(map[string]*MonthlyCollectionCohort)
	for _, rec := range recs {
		startMonth := time.Date(rec.StartDate.Year(), rec.StartDate.Month(), 1, 0, 0, 0, 0, time.UTC)
		cohortKey := startMonth.Format("2006-01")

		// Number of installments from total/installment, capped by end_date.
		n := 1
		if rec.InstallmentAmount > 0 {
			n = int(math.Ceil(rec.TotalAmount / rec.InstallmentAmount))
			if n < 1 {
				n = 1
			}
		}
		if !rec.EndDate.IsZero() && rec.EndDate.After(rec.StartDate) {
			endMonth := time.Date(rec.EndDate.Year(), rec.EndDate.Month(), 1, 0, 0, 0, 0, time.UTC)
			maxN := (endMonth.Year()-startMonth.Year())*12 + int(endMonth.Month()-startMonth.Month()) + 1
			if maxN >= 1 && maxN < n {
				n = maxN
			}
		}

		// Cancelled mandates: stop expecting installments after the cancel month
		// and drop the row entirely if nothing was ever paid.
		isCancelled := strings.EqualFold(rec.Status, "Cancelled")
		cutoffIdx := n
		if isCancelled {
			totalPaid := 0.0
			for _, v := range paidByMandateMonth[rec.MandateID] {
				totalPaid += v
			}
			if totalPaid <= 0 {
				continue
			}
			cancelMonth := time.Date(rec.UpdatedAt.Year(), rec.UpdatedAt.Month(), 1, 0, 0, 0, 0, time.UTC)
			diff := (cancelMonth.Year()-startMonth.Year())*12 + int(cancelMonth.Month()-startMonth.Month())
			cutoffIdx = diff + 1
			if cutoffIdx < 1 {
				cutoffIdx = 1
			}
			if cutoffIdx > n {
				cutoffIdx = n
			}
		}

		entries := make([]MonthlyCollectionMonth, 0, n)
		for i := 0; i < n; i++ {
			mt := startMonth.AddDate(0, i, 0)
			label := mt.Format("2006-01")
			expected := rec.InstallmentAmount
			if i == n-1 { // last installment may be a smaller remainder
				last := rec.TotalAmount - rec.InstallmentAmount*float64(n-1)
				if last > 0 && last < rec.InstallmentAmount {
					expected = last
				}
			}
			if i >= cutoffIdx {
				expected = 0
			}
			entry := MonthlyCollectionMonth{Month: label, Expected: expected}
			if paid, ok := paidByMandateMonth[rec.MandateID][label]; ok {
				entry.Paid = paid
				entry.HasPaid = true
			}
			entries = append(entries, entry)
		}

		// Carry-over: allocate all payments across installments in order so an
		// overpayment in month N retires earlier shortfalls.
		remaining := 0.0
		for _, e := range entries {
			remaining += e.Paid
		}
		for i := range entries {
			alloc := entries[i].Expected
			if alloc > remaining {
				alloc = remaining
			}
			if alloc < 0 {
				alloc = 0
			}
			entries[i].Outstanding = entries[i].Expected - alloc
			if entries[i].Outstanding < 0 {
				entries[i].Outstanding = 0
			}
			remaining -= alloc
		}

		loanID := fmt.Sprintf("L-%d", rec.MandateID)
		if rec.BranchName != "" {
			first := strings.ToLower(strings.Fields(rec.BranchName)[0])
			loanID = fmt.Sprintf("%s-%d", first, rec.MandateID)
		}

		// Cancelled mandates are written off at cancellation: obligation == paid.
		effectiveTotal := rec.TotalAmount
		if isCancelled {
			effectiveTotal = 0
			for _, e := range entries {
				effectiveTotal += e.Paid
			}
		}

		row := MonthlyCollectionRow{
			MandateID:         rec.MandateID,
			CustomerID:        rec.CustomerID,
			CustomerName:      rec.CustomerName,
			CheckNumber:       rec.CheckNumber,
			BranchName:        rec.BranchName,
			LoanID:            loanID,
			InstallmentAmount: rec.InstallmentAmount,
			TotalAmount:       effectiveTotal,
			StartDate:         rec.StartDate.Format("2006-01-02"),
			EndDate:           rec.EndDate.Format("2006-01-02"),
			FrequencyType:     rec.FrequencyType,
			Frequency:         rec.Frequency,
			Status:            rec.Status,
			Months:            entries,
		}

		coh, ok := cohortMap[cohortKey]
		if !ok {
			coh = &MonthlyCollectionCohort{Month: cohortKey}
			cohortMap[cohortKey] = coh
		}
		if n > coh.MaxMonths {
			coh.MaxMonths = n
		}
		coh.Rows = append(coh.Rows, row)
	}

	// Emit cohorts newest-first, with per-cohort column labels.
	cohorts := make([]MonthlyCollectionCohort, 0, len(cohortMap))
	for i := len(cohortMonths) - 1; i >= 0; i-- {
		m := cohortMonths[i]
		coh, ok := cohortMap[m]
		if !ok {
			continue
		}
		startMonth, _ := time.Parse("2006-01", coh.Month)
		labels := make([]string, 0, coh.MaxMonths)
		for i := 0; i < coh.MaxMonths; i++ {
			labels = append(labels, startMonth.AddDate(0, i, 0).Format("2006-01"))
		}
		coh.MonthLabels = labels
		cohorts = append(cohorts, *coh)
	}

	_ = json.NewEncoder(w).Encode(map[string]any{
		"from":    from.Format("2006-01"),
		"to":      to.Format("2006-01"),
		"cohorts": cohorts,
	})
}
```

Ensure imports include: `database/sql`, `encoding/json`, `fmt`, `math`,
`net/http`, `strings`, `time`.

### 1c. Register the route

In `backend/main.go`, alongside the other report routes:

```go
r.With(handlers.RequirePermission("reports.read")).Get("/api/reports/monthly-collection", reportHandler.MonthlyCollectionReport)
```

---

## 2. Frontend — API client

In `frontend/src/api.js` add:

```js
export async function fetchMonthlyCollection(authToken, { from, to } = {}) {
  const params = new URLSearchParams();
  if (from) params.append('from', from);
  if (to) params.append('to', to);
  const qs = params.toString();
  const url = `${API_BASE_URL}/api/reports/monthly-collection${qs ? `?${qs}` : ''}`;
  const res = await fetch(url, { headers: getAuthHeaders(authToken) });
  return handleResponse(res);
}
```

This repo also exposes `fetchBranches(authToken)` — the component uses it for the
branch dropdown and branch-scope filtering. Make sure it exists.

---

## 3. Frontend — the React component

Create `frontend/src/components/MonthlyCollectionReport.jsx`. Copy the full file
from this repo (`frontend/src/components/MonthlyCollectionReport.jsx`) — it is
self-contained. Key behaviors to preserve:

- **State**: `fromMonth` defaults to ~22 months ago, `toMonth` to next month
  (`<input type="month">` controls). `Apply` button calls `fetchMonthlyCollection`.
- **Branch scoping in the UI**: reads `user.has_all_branches`, `user.branch_ids`,
  `user.branch_name` from context; builds `allowedBranchNames` and filters rows so
  a branch-scoped user never sees other branches even if the API returned them.
- **Filters**: free-text search (name / check no / loan id) + branch `<select>`.
- **`CohortTable`** renders one table per cohort:
  - Columns: `S/N | Name | Check No | Branch | [per month: Paid | Out] | Total Paid | Total Amount | Balance`.
  - A green check icon (`lucide-react` `Check`) when an installment is fully paid;
    amber highlight when partially paid; outstanding amount otherwise.
  - Row tint + status badge for Cancelled (rose) / Liquidated (sky) mandates.
  - `tfoot` totals row: per-month paid + outstanding column sums and grand
    Total Paid / Total Amount / Balance.
- Empty/loading/error states.

If `lucide-react` is not installed in the other repo, run
`npm i lucide-react` in `frontend/` (or replace the `<Check />` with an inline SVG / unicode ✓).

---

## 4. Frontend — wire it into navigation

The page key is `monthlyCollectionReport`, path
`/reports-monthly-collection.html`. Apply these four edits:

**`frontend/src/navigation.js`** — add to both maps:

```js
// PAGE_TO_PATH
monthlyCollectionReport: '/reports-monthly-collection.html',
// PATH_TO_PAGE
'/reports-monthly-collection.html': 'monthlyCollectionReport',
```

**`frontend/src/App.jsx`** — import and render:

```jsx
import { MonthlyCollectionReport } from './components/MonthlyCollectionReport';
// ...inside the page switch:
{currentPage === 'monthlyCollectionReport' && <MonthlyCollectionReport />}
```

**`frontend/src/components/Sidebar.jsx`** — add a "Monthly Collection" item under
the Reports submenu (both desktop and mobile blocks), mirroring the existing
`mandates` / `payments` sub-items:

```jsx
<button
  id="nav_reports_monthly_collection"
  name="nav_reports_monthly_collection"
  type="button"
  onClick={() => setCurrentPage('monthlyCollectionReport')}
  className={reportSubItemClasses('monthlyCollection')}
>
  Monthly Collection
</button>
```

Also extend the active-state helpers so `monthlyCollection` /
`monthlyCollectionReport` count as "active" (search Sidebar.jsx for where
`mandates`/`payments` report keys are compared and add the new key).

**`frontend/reports-monthly-collection.html`** — create the entry HTML (Vite
auto-globs `*.html` at the project root, so this becomes its own bundle). Copy
any existing `reports-*.html` file verbatim; they all just mount `/src/main.jsx`:

```html
<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>MASCO FINANCE</title>
  </head>
  <body>
    <div id="root"></div>
    <script type="module" src="/src/main.jsx"></script>
  </body>
</html>
```

No `vite.config.mjs` change is needed if it already globs root `*.html`
(this repo does). Otherwise add the new file to `build.rollupOptions.input`.

---

## 5. Business rules — do not skip these (they are the subtle bits)

1. **Cohort = loan start month**, derived from `mandates.start_date`. Newest
   cohort is rendered first.
2. **Installment count** `n = ceil(total_amount / installment_amount)`, capped by
   the span implied by `end_date`. The **last** installment may be a smaller
   remainder.
3. **Payments are bucketed by installment cycle, not calendar month.** Use the
   mandate's start day: a payment dated before the start-day rolls into the
   previous cycle (`if payDate.Day() < start.Day() { diff-- }`).
4. **Carry-over allocation**: sum all of a mandate's payments and allocate to
   installments in order, so overpayments retire earlier outstanding amounts.
   `Outstanding = Expected - allocated` (never negative).
5. **Excluded statuses**: mandates `Waiting Approval` / `Rejected` are excluded;
   payments with status `Failed` / `Reversed` / `Cancelled` are excluded.
6. **Cancelled mandates**: drop expected installments after the cancellation
   month (`mandates.updated_at`), drop the row entirely if nothing was paid, and
   set the effective `total_amount` (and Balance) to what was actually paid.
7. **Branch scoping is enforced twice**: in the SQL (`getUserBranchScope`) and
   again in the React `filterRow` for defense in depth.
8. **Window clamp**: max 24 months between `from` and `to`; defaults to the last
   ~24 months.

---

## 6. Verify

- Backend: `cd backend && go build ./...` then run and hit
  `GET /api/reports/monthly-collection?from=2024-01&to=2025-01` with a valid
  bearer token. Expect `{ from, to, cohorts: [...] }`.
- Frontend: `cd frontend && npm run dev`, open the new sidebar item, confirm
  cohorts render, month/branch/search filters work, and totals add up.
- Spot-check a known customer: per-month Paid sums to Total Paid; Balance =
  Total Amount − Total Paid; a fully-paid month shows the green check.
```
