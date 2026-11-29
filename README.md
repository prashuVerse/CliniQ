# CliniQ — Patient-Controlled Digital Health Records

CliniQ lets patients upload their medical documents and share their details with doctors through **time-limited QR codes** or **explicit consent requests**. A Go backend enforces who can see what; Gemini produces an AI summary of the patient's own records.

Started in January 2026 by a team of three for **Google Developer Groups — Build with AI 2026** (semi-finalist). The project was extended in November 2026 with role-based authorization, access-grant enforcement, S3 record storage, OTP verification, Gemini model fallback, and a patient dashboard connected to live data.

> **Demo project.** Do not upload real medical records. See [Known limitations](#known-limitations).

**Live demo** (free-tier hosting, so the first request after idle can take a while)
- Frontend: https://clini-q-delta.vercel.app
- API: https://cliniq-65r8.onrender.com (health check: `/health`)

---

## What it does

| Role | Capabilities |
|---|---|
| **Patient** | Log in with a phone-number OTP (demo mode), upload prescriptions (PDF/TXT, up to 10 MB), generate time-limited QR codes, approve or reject doctor access requests, revoke QR tokens, run an AI analysis of their own records |
| **Doctor** | Log in with Doctor ID + Hospital ID + password, send consent requests to a patient, scan a patient's QR code, and view the patient profile the grant allows |

**Access model**

- **QR access:** single-use token, random 256-bit value, configurable expiry (1 minute to 24 hours), `BASIC` or `FULL` scope. A scan creates a grant bound to the scanning doctor. Possession of an unscanned token is not enough to read data.
- **Consent access:** a doctor requests access by patient ID; the patient accepts or rejects. Accepting creates a grant for that doctor.
- **Scope:** `BASIC` returns the profile fields; `FULL` additionally includes the Aadhaar number.
- Doctors receive **profile data only**. Prescription endpoints are patient-only.

---

## Architecture

```mermaid
flowchart LR
  UI["Next.js frontend<br/>(Vercel)"] -- "HTTPS + JWT" --> API["Go + Gin API<br/>(Render)"]
  API --> DB[(PostgreSQL)]
  API -- "optional" --> S3[(AWS S3<br/>prescription files)]
  API -- "record analysis" --> G["Gemini API"]
```

Backend layout: handlers (auth, consent, QR, prescriptions, doctor data, AI) → middleware (JWT validation, role checks, request logging) → GORM models → PostgreSQL. Prescription files go to S3 when configured, otherwise to local disk.

---

## Tech stack

- **Frontend:** Next.js 16, React 19, TypeScript 5, Tailwind CSS 4, Framer Motion
- **Backend:** Go 1.24, Gin, GORM, golang-jwt, bcrypt, AWS SDK for Go v2
- **Data:** PostgreSQL, AWS S3 (optional object storage)
- **AI:** Google Gemini API, with a configurable fallback model
- **Hosting:** Render (API), Vercel (frontend), Neon (PostgreSQL)

---

## Quick start

**Prerequisites:** Node.js 20.9+, Go 1.24+, PostgreSQL 14+

```bash
git clone https://github.com/prashuVerse/CliniQ.git
cd CliniQ
```

**1. Backend**

```bash
cd backend_api/cmd
cp ../../.env.example .env     # then edit: DATABASE_URL, JWT_SECRET, GEMINI_API_KEY
go run main.go                 # serves on :8080
curl http://localhost:8080/health
# {"service":"CliniQ","status":"healthy"}
```

Run it from `backend_api/cmd` so the `.env` file is picked up. On start-up the server creates the schema and inserts demo accounts (see [Demo accounts](#demo-accounts)).

**2. Frontend** (from the repository root)

```bash
echo "NEXT_PUBLIC_API_URL=http://localhost:8080/api" > .env.local
npm install
npm run dev                    # http://localhost:3000
```

**3. Tests**

```bash
cd backend_api && go test ./...
```

### Environment variables

| Variable | Required | Purpose |
|---|---|---|
| `DATABASE_URL` | yes | PostgreSQL connection string |
| `JWT_SECRET` | yes | Signing key for JWTs |
| `GEMINI_API_KEY` | for AI analysis | Gemini API key (server-side only) |
| `GEMINI_MODEL`, `GEMINI_FALLBACK_MODEL` | no | Primary and fallback model names; the fallback is tried when the primary returns HTTP 503 |
| `OTP_DEBUG_MODE` | demo only | When `true`, the OTP is returned to the browser for console display instead of being sent by SMS |
| `PORT` | no | Defaults to `8080` |
| `OBJECT_STORAGE_BUCKET`, `OBJECT_STORAGE_REGION` | for S3 | Enable S3 storage for prescription files |
| `OBJECT_STORAGE_ACCESS_KEY_ID`, `OBJECT_STORAGE_SECRET_ACCESS_KEY` | no | Static credentials; omit to use the runtime's AWS credential provider |
| `OBJECT_STORAGE_ENDPOINT`, `OBJECT_STORAGE_USE_PATH_STYLE` | no | For S3-compatible stores |
| `NEXT_PUBLIC_API_URL` | frontend | Base URL of the API, e.g. `http://localhost:8080/api` |

Never commit real keys. `.env` files are git-ignored.

---

## API reference

All routes are under `/api`. "Auth" lists the role the JWT must carry.

### Authentication

| Method | Endpoint | Auth | Description |
|---|---|---|---|
| POST | `/auth/patient/otp` | none | Request a login code for a registered phone number. Returns `challenge_id` and expiry |
| POST | `/auth/patient` | none | Verify the code and return a JWT |
| POST | `/auth/doctor` | none | Doctor login |

```jsonc
// POST /auth/patient/otp
{ "phone": "9876543210" }

// POST /auth/patient
{ "phone": "9876543210", "challenge_id": "<from previous call>", "otp": "<6-digit code>" }

// POST /auth/doctor
{ "doctorid": "DOC-001", "hospitalid": "HOSP-001", "password": "<password>" }
```

OTP rules: 6 digits, valid for 5 minutes, 5 verification attempts per challenge, 3 code requests per 10 minutes. JWTs expire after 24 hours.

### Patient

| Method | Endpoint | Description |
|---|---|---|
| GET | `/patient/me` | Own profile |
| POST | `/prescription/upload` | Multipart upload: `file` (PDF or TXT, max 10 MB) and optional `description` |
| GET | `/prescription/list` | List own prescriptions |
| GET | `/prescription/download/:id` | Download an own prescription |
| DELETE | `/prescription/:id` | Delete an own prescription |
| POST | `/ai/analyze` | Gemini analysis of own records (15 MB input cap) |
| POST | `/qr/generate` | Create a QR token: `{ "duration_minutes": 30, "access_level": "BASIC" }` |
| GET | `/qr/my-tokens` | List own QR tokens |
| DELETE | `/qr/:id` | Revoke a QR token |
| GET | `/consent/viewRequest` | Pending doctor requests |
| POST | `/consent/acceptRequest` | `{ "requestid": "..." }` |
| POST | `/consent/rejectRequest` | `{ "requestid": "..." }` |

### Doctor

| Method | Endpoint | Description |
|---|---|---|
| POST | `/consent/askRequest` | Request access: `{ "patientid": "PAT-001", "reason": "..." }` |
| POST | `/qr/scan` | Redeem a QR token: `{ "token": "..." }` |
| GET | `/doctor/patient/:id` | Patient profile, only with an active consent or QR grant |
| GET | `/doctor/patient-by-qr?token=...` | Patient profile for a token this doctor has scanned |

Requests with a missing or wrong-role token get `401`/`403`. Doctor lookups for a patient without a grant return the same `404` as a nonexistent patient, so patient IDs cannot be probed.

---

## Security measures

- HMAC-signed JWTs with validated signing method, 24-hour expiry and role claims; `PatientOnly` / `DoctorOnly` middleware on every protected route group
- Doctor passwords hashed with bcrypt
- Ownership checks on every prescription read, download and delete
- Doctor identity in the token is re-verified against the database before any patient data is returned
- Upload validation: file type allow-list (PDF, TXT) and 10 MB size limit; stored under server-generated names
- OTP challenges with expiry, attempt limits and request rate limits
- Request logging for the API

---

## Demo accounts

Seeded on start-up. All doctors use the password `password123`.

| Patients (phone) | Doctors (Doctor ID / Hospital ID) |
|---|---|
| Rahul Deshmukh — `9876543210` | DOC-001 / HOSP-001 |
| Priya Sharma — `9123456789` | DOC-002 / HOSP-001 |
| Amit Kumar — `8765432109` | DOC-003 / HOSP-002 |

With `OTP_DEBUG_MODE=true`, the patient login page prints the OTP to the browser console.

---

## Known limitations

This is a hackathon project. Things to know before reusing any of it:

- **Demo OTP.** Codes are generated and verified server-side, but in demo mode they are returned to the browser, not sent by SMS. This does not prove ownership of a phone number.
- **Seeded demo data and shared password.** Demo accounts are created on every start-up. Disable or remove them for any real deployment.
- **Consent grants do not expire and cannot be revoked.** Only QR tokens have an expiry and a revoke endpoint.
- **Doctor dashboard UI is partly mocked.** The consent-request form calls the API, but the QR scanner, patient summary card and AI timeline on the doctor dashboard use hardcoded sample data. The backend endpoints for those flows are implemented and tested but not yet wired to that page.
- **Reminders are frontend-only.** Medication reminders live in client state and are not stored by the backend.
- **ABHA ID is stored and displayed only.** There is no integration with the Ayushman Bharat Health Account system.
- **AI analysis sends the patient's uploaded records to the Gemini API.** The output is a summary, not medical advice, and CliniQ is not a medical device.

---

## Roadmap

- [x] Time-limited, single-use QR access with BASIC/FULL scopes and patient revocation
- [x] Consent request, accept and reject workflow
- [x] Prescription upload and management with optional S3 storage
- [x] Gemini record analysis with model fallback
- [ ] SMS carrier integration for OTP (the OTP logic is already implemented; a carrier service can be plugged in later)
- [ ] Expiring and revocable consent grants
- [ ] Doctor-side prescription access, scoped by grant
- [ ] Wire the doctor dashboard to the scan and patient-data endpoints
- [ ] ABHA integration (the ABHA ID is currently stored and displayed only)
- [ ] Access audit log
- [ ] Multi-language support (Hindi, Marathi)

---

## Project structure

```
CliniQ/
├── app/                      # Next.js App Router (login, patient and doctor dashboards, components)
├── lib/                      # API client (api.ts), client state (store.tsx)
├── public/                   # Static assets
└── backend_api/              # Go backend
    ├── cmd/main.go           # Entry point and routes
    ├── handlers/             # auth, consent, QR, prescriptions, doctor data, Gemini (+ tests)
    ├── middleware/           # JWT auth, role checks, logging (+ tests)
    ├── models/               # GORM models
    ├── storage/              # Object-store abstraction and S3 implementation
    ├── db/                   # Database setup
    ├── seeds/                # Demo data seeder
    └── render.yaml           # Render service definition
```

---

## Team

- **Prasad Naik** ([@PrasadNaik1310](https://github.com/PrasadNaik1310)) — backend API, authentication and access control, QR and consent flows, prescription storage (S3), Gemini integration, tests, deployment
- **Prashu Gupta** ([@prashuVerse](https://github.com/prashuVerse)) — frontend UI and dashboards
<!-- add third teammate and role here -->
