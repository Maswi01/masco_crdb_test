# Callback Tester (Mini System)

This is a small standalone Go **mini-system** that simulates CRDB's mandate endpoint and provides its own lightweight frontend to drive callbacks into your backend. It is completely separate from the main frontend and backend apps.

It gives you two things:

- A fake CRDB mandate endpoint that your backend can call instead of the real bank.
- A simple HTML UI to see received mandates and send `REQUEST_STATUS` / `PAYMENT_STATUS` callbacks to `/api/crdb/callback`.

## Requirements

- Go 1.20+ installed on your machine.
- Backend running (for example) at `https://mandate.mascofinance.co.tz`.

## 1. Run the mini-system server

From the repo root:

```powershell
cd tools/callbacktester
go run . `
  -listen ":9090" `
  -backend "https://mascofinance.co.tz"
```

This starts an HTTP server at `http://localhost:8090` with:

- `GET /` – HTML UI.
- `POST /auth/login` – authenticate using the same users table as the main system.
- `POST /sim/mandate` – fake CRDB mandate endpoint (no auth, used by backend).
- `GET /sim/state` – JSON list of mandates received by the simulator (requires auth).
- `POST /sim/callback` – forwards a callback payload to `<backend>/api/crdb/callback` (requires auth).

### Database and auth

The mini-system now connects directly to the same MySQL database as the main backend using the following environment variables (with the same defaults):

- `DB_USER`
- `DB_PASSWORD`
- `DB_HOST`
- `DB_PORT`
- `DB_NAME`
- `JWT_SECRET`

When you log in from the mini-system UI, it checks the `users` table and verifies the bcrypt `password_hash` column in exactly the same way as the main backend, then issues a short-lived JWT signed with `JWT_SECRET`. This token is sent as a Bearer token for `/sim/state` and `/sim/callback`.

## 2. Route Create Mandate through this mini-system

In your backend environment (for local testing), point `SIMBANKING_EP` to the simulator instead of the real CRDB URL, for example:

```powershell
$env:SIMBANKING_EP = "http://localhost:9090/sim/mandate"
cd backend
go run .
```

Because `CreateMandate` reads `SIMBANKING_EP` via `loadCRDBConfig`, all new mandates will now call the mini-system instead of CRDB. The simulator responds with a CRDB-like success JSON (`statusCode = 200`, `message = "Success"`, `data.reference` etc.), so the backend will:

- Treat the request as accepted.
- Insert a row into `mandates` with status `Waiting Approval`.

No real CRDB is involved in this flow.

## 3. Use the frontend to drive callbacks

Open the mini-system UI in a browser:

- `http://localhost:9090/`

From there you can:

1. **See received mandates**
   - The top table lists each mandate that the backend sent to `/sim/mandate`.
   - It shows `requestId`, reference, phone, account, total amount, and received time.

2. **Send callbacks to the backend**
   - Select a `Request ID` from the dropdown.
   - Choose callback type:
     - `REQUEST_STATUS` with status `APPROVED`, `REJECTED`, or `CANCELLED`.
     - `PAYMENT_STATUS` with status `SUCCESS`, `failed`, or `insufficient_amount`.
   - Optionally set amount/phone/account for `PAYMENT_STATUS SUCCESS`.
   - Click "Send Callback".

The mini-system will POST the appropriate JSON to:

- `<backend>/api/crdb/callback`

The UI shows:

- HTTP status code from the backend.
- Raw JSON response (including `mandate_status`, `payment_status`, `total_paid`, etc.).

This lets you test the full lifecycle:

- Frontend &rarr; Backend `/api/mandates` &rarr; Mini-system `/sim/mandate` (mandate saved as `Waiting Approval`).
- Mini-system UI &rarr; Backend `/api/crdb/callback` to transition mandates and record payments.
