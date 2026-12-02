# CRDB Direct Debit Frontend

React + Vite + Tailwind single-page frontend for CRDB Direct Debit mock dashboard.

## Scripts

- `npm run dev` - start dev server
- `npm run build` - build for production
- `npm run preview` - preview build

## Collection Reports

Office Reports includes Monthly Collection, Collection Exceptions, and Period
Collection. All payment reporting uses the shared 19th-to-18th business month;
mandate start dates determine schedules and cohort groups, not payment windows.

Collection Exceptions includes account numbers, missed/partial deductions,
repeated incomplete cycles, and late settlements. Period Collection separates
opening arrears, scheduled amounts, prepaid amounts, current dues, collections,
advances, and remaining obligations. Both new reports support branch/search
filters and Excel export and require the backend's `reports.read` permission.

Build verification: `npm run build`.

Browser verification: with Playwright and Chromium installed and the frontend
running, execute `node scripts/test-collection-reports.mjs`. This uses sample
API responses, not live customer data. Set `PLAYWRIGHT_MODULE` to an external
Playwright `index.mjs` when it is not installed in this project, and optionally
set `REPORT_TEST_URL` for a non-default preview URL.
