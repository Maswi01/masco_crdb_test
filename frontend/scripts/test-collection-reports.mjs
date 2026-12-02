import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';

const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const ExcelJS = createRequire(import.meta.url)('exceljs');
const baseURL = process.env.REPORT_TEST_URL || 'http://localhost:5173';
const browser = await chromium.launch({ headless: true });
const identity = { mandate_id: 1, request_id: 'MANDATE-REQ-1', customer_name: 'Sample Customer', check_number: '123', account_number: '00123456789', branch_id: 2, branch_name: 'Njombe', status: 'Active' };
const second = { ...identity, mandate_id: 2, request_id: 'MANDATE-REQ-2', customer_name: 'Second Customer', account_number: '00987654321', branch_id: 3, branch_name: 'Tegeta' };
const periodRows = [
  { ...identity, opening_arrears: 50, scheduled_this_month: 100, expected: 150, received: 120, collected_arrears: 50, collected_current: 70, collected: 120, remaining: 30 },
  { ...second, opening_arrears: 0, scheduled_this_month: 100, expected: 100, received: 0, collected_arrears: 0, collected_current: 0, collected: 0, remaining: 100 },
];
const exceptionRows = [
  { ...identity, category: 'partial', opening_arrears: 167000, installment_due: 167000, total_expected: 334000, received_in_cycle: 310693.14, applied_to_arrears: 167000, applied_to_installment: 143693.14, shortfall: 23306.86, outstanding_now: 23306.86, consecutive_incomplete: 2, consecutive_partial: 2, completed_at: '', settled_late: false },
  { ...second, category: 'no_collection', opening_arrears: 0, installment_due: 100000, total_expected: 100000, received_in_cycle: 0, applied_to_arrears: 0, applied_to_installment: 0, shortfall: 100000, outstanding_now: 100000, consecutive_incomplete: 1, consecutive_partial: 0, completed_at: '', settled_late: false },
];

try {
  for (const width of [1440, 390]) {
    const context = await browser.newContext({ viewport: { width, height: 900 }, serviceWorkers: 'block' });
    await context.addInitScript(() => {
      localStorage.setItem('authToken', 'report-test-token');
      localStorage.setItem('authUser', JSON.stringify({ first_name: 'Tester', permissions: ['reports.read'], has_all_branches: true }));
    });
    let failRequest = false;
    await context.route('**/api/reports/**', async (route) => {
      if (failRequest) return route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ error: 'Sample report failure' }) });
      const url = new URL(route.request().url());
      const month = url.searchParams.get('month');
      const [year, number] = month.split('-').map(Number);
      const end = new Date(Date.UTC(year, number, 18)).toISOString().slice(0, 10);
      await route.fulfill({ json: { month, period_start: `${month}-19`, period_end: end, as_of: url.searchParams.get('as_of'), provisional: false, cash_received_by_status: [{ branch_id: 2, branch_name: 'Njombe', status: 'Active', amount: 70 }, { branch_id: 2, branch_name: 'Njombe', status: 'Completed', amount: 50 }, { branch_id: 4, branch_name: 'HQ', status: 'Cancelled', amount: 20 }], rows: url.pathname.endsWith('collection-exceptions') ? exceptionRows : periodRows } });
    });
    const page = await context.newPage();
    const errors = [];
    page.on('pageerror', (error) => errors.push(error.message));
    for (const exceptions of [false, true]) {
      const path = exceptions ? 'reports-collection-exceptions.html' : 'reports-period-collection.html';
      await page.goto(`${baseURL}/${path}`);
      await page.getByRole('columnheader', { name: 'S/N', exact: true }).waitFor();
      await page.getByRole('cell', { name: '00123456789', exact: true }).waitFor();
      const secondCustomerRow = page.getByRole('row').filter({ hasText: 'Second Customer' });
      assert.equal(await secondCustomerRow.getByRole('cell').nth(0).innerText(), '2');
      await page.getByLabel('Collection month', { exact: true }).fill('2026-06');
      await page.getByRole('cell', { name: '00123456789', exact: true }).waitFor();
      await page.getByText('2026-06-19 to 2026-07-18', { exact: false }).waitFor();
      assert.equal(await page.getByLabel('As of', { exact: true }).inputValue(), '2026-07-18');
      if (exceptions) {
        await page.getByRole('columnheader', { name: 'Request ID', exact: true }).waitFor();
        await page.getByRole('cell', { name: 'MANDATE-REQ-1', exact: true }).waitFor();
        await page.getByLabel('Exception category').selectOption('repeated_partial');
        assert.equal(await page.getByRole('cell', { name: '00987654321', exact: true }).count(), 0);
        await page.getByRole('cell', { name: 'Deducted / shortfall remains', exact: true }).waitFor();
        await page.getByRole('columnheader', { name: 'Total to Collect', exact: true }).waitFor();
        await page.getByRole('columnheader', { name: 'Applied to Previous Arrears', exact: true }).waitFor();
        const exceptionRow = page.getByRole('row').filter({ hasText: 'Sample Customer' });
        assert.equal(await exceptionRow.getByRole('cell').nth(0).innerText(), '1');
        assert.equal(await exceptionRow.getByRole('cell').nth(9).innerText(), '334,000');
        assert.equal(await exceptionRow.getByRole('cell').nth(10).innerText(), '310,693.14');
        assert.equal(await exceptionRow.getByRole('cell').nth(12).innerText(), '143,693.14');
        assert.equal(await exceptionRow.getByRole('cell').nth(13).innerText(), '23,306.86');
        await page.getByLabel('Exception category').selectOption('no_collection');
        await page.getByRole('cell', { name: '00987654321', exact: true }).waitFor();
        await page.getByLabel('Exception category').selectOption('all');
      } else {
        await page.getByText('48%', { exact: true }).waitFor();
        await page.getByText('Cash Received (TZS)', { exact: true }).waitFor();
        await page.getByRole('columnheader', { name: 'Expected This Month (net)', exact: true }).waitFor();
        await page.getByRole('columnheader', { name: 'Expected Including Arrears', exact: true }).waitFor();
        const arrearsFilter = page.getByRole('checkbox', { name: 'Include opening arrears in applied, unpaid, and collection-rate totals', exact: true });
        await arrearsFilter.uncheck();
        await page.getByRole('columnheader', { name: 'Expected Including Arrears', exact: true }).waitFor();
        await page.getByText('Expected this month only (TZS)', { exact: true }).waitFor();
        assert.ok(await page.getByText('200', { exact: true }).count() > 0);
        await page.getByText('Applied to Current Month (TZS)', { exact: true }).waitFor();
        assert.ok(await page.getByText('70', { exact: true }).count() > 0);
        assert.ok(await page.getByRole('columnheader', { name: 'Expected Including Arrears', exact: true }).count() > 0);
        assert.equal(await page.getByRole('columnheader', { name: 'Current Due', exact: true }).count(), 0);
        assert.equal(await page.getByRole('columnheader', { name: 'Prepaid', exact: true }).count(), 0);
        assert.equal(await page.getByRole('columnheader', { name: 'Advance', exact: true }).count(), 0);
        await page.getByText('Completed:', { exact: false }).waitFor();
        await page.getByText('Active:', { exact: false }).waitFor();
      }
      await page.getByLabel('Branch', { exact: true }).selectOption('2');
      assert.equal(await page.getByRole('cell', { name: '00987654321', exact: true }).count(), 0);
      if (!exceptions) {
        await page.getByLabel('Branch', { exact: true }).selectOption('4');
        await page.getByText('Cash Received (TZS)', { exact: true }).waitFor();
        assert.equal(await page.getByText('20', { exact: true }).count(), 2);
        assert.equal(await page.getByRole('cell', { name: '00123456789', exact: true }).count(), 0);
        await page.getByLabel('Branch', { exact: true }).selectOption('2');
      }
      const downloadPromise = page.waitForEvent('download');
      await page.getByRole('button', { name: 'Export Excel', exact: true }).click();
      const download = await downloadPromise;
      assert.ok(download.suggestedFilename().endsWith('.xlsx'));
      const workbook = new ExcelJS.Workbook();
      await workbook.xlsx.load(await readFile(await download.path()));
      assert.equal(workbook.worksheets[0].getRow(2).getCell(1).value, 1);
      const accountColumn = workbook.worksheets[0].getRow(1).values.indexOf('Account Number');
      assert.equal(workbook.worksheets[0].getRow(2).getCell(accountColumn).value, '00123456789');
      if (exceptions) {
        const requestIDColumn = workbook.worksheets[0].getRow(1).values.indexOf('Request ID');
        assert.ok(requestIDColumn > 0);
        assert.equal(workbook.worksheets[0].getRow(2).getCell(requestIDColumn).value, 'MANDATE-REQ-1');
      }
      if (!exceptions) {
        const installmentExpectedColumn = workbook.worksheets[0].getRow(1).values.indexOf('Expected This Month (net)');
        const arrearsExpectedColumn = workbook.worksheets[0].getRow(1).values.indexOf('Expected Including Arrears');
        assert.ok(installmentExpectedColumn > 0);
        assert.ok(arrearsExpectedColumn > 0);
        assert.equal(workbook.worksheets[0].getRow(2).getCell(installmentExpectedColumn).value, 100);
        assert.equal(workbook.worksheets[0].getRow(2).getCell(arrearsExpectedColumn).value, 150);
      }
      await page.getByLabel('Branch', { exact: true }).selectOption('all');
      await page.getByLabel('Search customers').fill('does-not-exist');
      await page.getByText('No matching mandates.', { exact: true }).waitFor();
      await page.getByLabel('Search customers').fill('');
      await page.getByRole('cell', { name: '00123456789', exact: true }).waitFor();
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `Page overflow at ${width}px: ${path}`);
      await page.screenshot({ path: `/tmp/masco-${exceptions ? 'exceptions' : 'period'}-${width}.png`, fullPage: true });
      failRequest = true;
      await page.getByRole('button', { name: 'Refresh report', exact: true }).click();
      await page.getByRole('alert').waitFor();
      failRequest = false;
      await page.getByRole('button', { name: 'Refresh report', exact: true }).click();
      await page.getByRole('cell', { name: '00123456789', exact: true }).waitFor();
      assert.deepEqual(errors, []);
      console.log(`PASS ${path} at ${width}px: dates, filters, Excel account numbers, empty/error states, no overflow`);
    }
    await context.close();
  }
} finally {
  await browser.close();
}