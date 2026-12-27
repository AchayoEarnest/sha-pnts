# SHA-PNTS: core backend (first increment)

## Run on a Mac without Docker
`bash start.sh`

## Run with Docker
Create `.env` with `DB_PASSWORD` (letters and digits) and `JWT_SECRET` (32+ characters), then `docker compose up --build`.
Open http://localhost:3000. Development users: `clerk`, `officer`, `manager` and `ward` (Medical department), password `DevOnly#2026`.

    curl -s localhost:8080/api/v1/auth/login -d '{"username":"clerk","password":"DevOnly#2026"}'
    curl -s localhost:8080/api/v1/admissions -H "Authorization: Bearer $TOKEN" -d '{"patient_number":"TEST-1","admission_number":"ADM-1","first_name":"Test","last_name":"Patient","phone":"0700000000","department":"Medical","preference":"SHA","sms_consent":true}'

## SMS (mock)
Nothing is actually sent. Consented messages are processed every 10 seconds, with up to 5 attempts. One reminder goes out after `REMINDER_AFTER` (default 2h; set `1m` to try it). Officers can list outcomes at `GET /api/v1/notifications`.

Upgrading from the earlier copy: the schema changed, so run `docker compose down -v` first. This erases the database.

## Search and changes
Clerks and officers can search patients and change a payment preference with a reason. Switching to cash closes an open referral. SMS consent is only captured at registration, so a case switched from cash gets no SMS.

This update changes the schema: run `docker compose down -v` first (erases the database).

## Architecture
React SPA -> Nginx (HTTPS) -> Go API -> PostgreSQL, with SSE for desk alerts and a notification outbox for SMS.
Planned layout as it grows: `backend/{cmd,internal/{auth,registration,referral,notify,discharge,reports},migrations}`, `frontend/src/{pages,components,api}`.

## Assumptions to confirm
- COMPLETED is allowed only from VERIFICATION_PENDING.
- NOT SURE creates a referral record so the desk can follow it up.
- A declared preference is never treated as verified SHA cover.

## Not built yet
coordinator notifications, refresh/logout, migration tool, backups, full test coverage, .

The web screens use plain CSS; Tailwind, shadcn/ui, TanStack Query, React Hook Form and Zod are not added yet.

Not ready for real patient data.

## Tests
`go test ./...`, then with the system running: `bash smoke.sh`.
Audit entries record attempted requests, not their outcome. Existing Docker databases need `docker compose down -v` (erases data).

## API and CI
Endpoints: `docs/openapi.json` (opens in Swagger Editor). GitHub Actions builds and checks every push.

## Real SMS
Default is the mock. To test with Africa's Talking, before `bash start.sh`:

    export SMS_PROVIDER=africastalking AT_USERNAME=sandbox AT_API_KEY=your-sandbox-key

Sandbox messages appear in their simulator. Never commit the key. See `docs/user-guide.md` for staff guides.
