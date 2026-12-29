# TableTap Privacy and Data Retention Guide

## Personal Data Inventory

| Field | Table | Purpose | Staff Visibility |
|---|---|---|---|
| `name` | `customers` | Greet guest & identify profile | Hidden from routine order lists |
| `phone_e164` | `customers` | OTP phone verification & duplicate prevention | Masked (`+91******3210`) in customer/staff responses |
| `date_of_birth` | `customers` | Required at MVP registration; optional future birthday offers | **Never** returned to waiter, kitchen, or routine order APIs |
| `marketing_consents` | `customer_consents` | Append-only evidence for explicit promotional consent (Phase 8) | Restricted admin/campaign service only |

## Guardrails Implemented
- OTPs, activation keys, session tokens, CSRF tokens, cookies, `Authorization` headers, full DOB, and full phone numbers are excluded from application logs and `audit_events.metadata`.
- Returning guests' verified `name` and `date_of_birth` are never silently overwritten during registration/login initiation (`pending_name` / `pending_dob` remain isolated on `otp_challenges`).
- Marketing consent checkbox is unchecked by default and strictly optional — it is never required to register or place orders.
- Transactional messages (OTP & order status) are strictly separated from promotional consent.

## Recommended Retention Policy (Confirm with Legal Before Launch)
- **Expired/consumed `otp_challenges`:** purge after `7` days.
- **Expired/revoked `customer_sessions` & `staff_sessions`:** purge after `30` days.
- **Closed `table_activation_keys`:** purge after `30` days.
- **Order records & snapshots:** retain per tax/accounting obligations (typically 6–8 years in India); anonymize customer link if deletion is requested after legal hold.
- **`audit_events`:** append-only; retain minimum 1 year for security investigation.

## Compliance Gate Before Production
- Publish a clear guest privacy notice explaining collection purpose for phone number and date of birth, retention duration, opt-out, correction, and deletion request contact.
- Obtain legal review of consent wording, DLT SMS sender/template compliance, and applicable Indian privacy/data-protection requirements (DPDP Act).
- Implement customer data export/deletion workflow (PRD AUTH-10) before broad public rollout.
