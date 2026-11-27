# Richsteve Academy — Neon to Supabase Migration
## Report 10: Comprehensive Rollback & Disaster Recovery Runbook

**Scope:** Failover decision matrix, pre-cutover vs post-cutover rollback procedures, data divergence mitigation, write-freeze protocol, and recovery verification.

---

### 1. Production Cutover Protocol: Maintenance Window & Write Freeze

To prevent data divergence and silent data loss between Neon and Supabase, cutover must follow a strict **Write Freeze Protocol**:

```mermaid
flowchart TD
    A["T-30m: Announce Scheduled Maintenance Window"] --> B["T-0: Initiate Application Write Freeze<br>(Set Maintenance Mode / Refuse Non-Admin Writes)"]
    B --> C["T+5m: Ensure 0 In-Flight Transactions on Neon"]
    C --> D["T+10m: Run backup-source.sh (Final Consistent Snapshot)"]
    D --> E["T+15m: Run restore-data-only.sh & repair-sequences.sh on Supabase"]
    E --> F["T+20m: Verification Suite (Row counts, Financials, Ledger, Integrity)"]
    F --> G["T+25m: Switch Render DATABASE_URL to Supabase Session Pooler"]
    G --> H["T+30m: Verify Live Traffic & Disable Maintenance Mode"]
```

#### Maintenance Mode Rules:
- Block public form submissions (`/register`, `/contact`, `/admissions`).
- Paystack Webhooks: Webhook requests return HTTP 503 during the 15-minute write-freeze window. Paystack's automated webhook retry mechanism will back off and re-deliver webhooks once the cutover completes.
- Database writes are halted on the source before the final dump is extracted.

---

### 2. Scenario A: Rollback BEFORE Production Traffic is Enabled

**Condition:** Migration or verification fails during staging, schema initialization, or data import before Render's `DATABASE_URL` is switched to Supabase.

#### Operational Impact:
- **Zero Production Impact.** Live school traffic is either suspended under maintenance mode or still reading from Neon.
- No student registrations, fee payments, or exam grades have been written to Supabase.

#### Execution Procedure:
1. **Halt Migration Scripts:** Terminate any running restore or verification scripts.
2. **Purge Disposable Target State:**
   Execute a clean schema reset on Supabase:
   ```sql
   DROP SCHEMA public CASCADE;
   CREATE SCHEMA public;
   GRANT ALL ON SCHEMA public TO postgres;
   GRANT ALL ON SCHEMA public TO public;
   ```
3. **Restore Service if in Maintenance:** If maintenance banner was enabled, disable it. Source Neon database remains in its exact pre-migration state.

---

### 3. Scenario B: Rollback AFTER Production Traffic is Enabled (Data Divergence Mitigation)

**Condition:** The Render web service has already been pointed to Supabase, live traffic has commenced, and a critical defect requires rolling back to Neon.

> [!CAUTION]
> **DO NOT simply switch `DATABASE_URL` back to Neon!**
> If Supabase has accepted live production writes (new student admissions, tuition fee payments, Paystack webhook callbacks, or attendance logs), reverting `DATABASE_URL` directly to Neon will cause **SILENT DATA LOSS** of all records created on Supabase during that window.

#### Data Divergence Reconciliation Runbook:

```mermaid
sequenceDiagram
    autonumber
    actor Admin as DBA / DevOps
    participant Target as Supabase (Active)
    participant Render as Render Web Service
    participant Source as Neon (Target of Rollback)

    Admin->>Render: Activate Immediate Maintenance Mode (Freeze Writes)
    Admin->>Target: Extract Delta Dump of New Records (Since Cutover Timestamp)
    Admin->>Source: Apply Delta Dump (Students, Payments, Audit Logs)
    Admin->>Source: Run verify-sequences.sh on Neon
    Admin->>Render: Revert DATABASE_URL to Neon & Clear Maintenance Mode
    Admin->>Admin: Verify Post-Rollback Integrity
```

#### Step-by-Step Execution:
1. **Immediate Write-Freeze on Supabase:**
   Block new transactions immediately to freeze the state:
   ```sql
   -- Set all user sessions to read-only or temporarily revoke write permissions
   ALTER ROLE postgres SET default_transaction_read_only = on;
   ```
2. **Export Delta Records Generated on Supabase:**
   Run delta queries extracting records created after the cutover timestamp ($T_{cutover}$):
   ```sql
   -- 1. Delta Payments
   COPY (SELECT * FROM payments WHERE created_at >= 'T_cutover') TO '/tmp/delta_payments.csv' WITH CSV HEADER;
   -- 2. Delta Students
   COPY (SELECT * FROM students WHERE created_at >= 'T_cutover') TO '/tmp/delta_students.csv' WITH CSV HEADER;
   -- 3. Delta Payment Approval Events
   COPY (SELECT * FROM payment_approval_events WHERE created_at >= 'T_cutover') TO '/tmp/delta_payment_events.csv' WITH CSV HEADER;
   -- 4. Delta Term Results & Remarks
   COPY (SELECT * FROM student_term_results WHERE created_at >= 'T_cutover') TO '/tmp/delta_results.csv' WITH CSV HEADER;
   ```
3. **Apply Delta Records to Neon:**
   Import delta records into the Neon database to reconcile differences:
   ```bash
   psql "$SOURCE_DATABASE_URL" -c "\copy payments FROM '/tmp/delta_payments.csv' WITH CSV HEADER;"
   psql "$SOURCE_DATABASE_URL" -c "\copy students FROM '/tmp/delta_students.csv' WITH CSV HEADER;"
   ```
4. **Re-synchronize Sequences on Neon:**
   ```bash
   TARGET_DATABASE_URL="$SOURCE_DATABASE_URL" ./scripts/neon-to-supabase/repair-sequences.sh --confirm
   ```
5. **Revert Render Configuration:**
   - In Render Dashboard $\rightarrow$ **Services** $\rightarrow$ **richsteve-academy** $\rightarrow$ **Environment**.
   - Change `DATABASE_URL` back to Neon.
   - Click **Save Changes** (triggers rolling restart).
6. **Post-Rollback Verification:**
   - Access `https://richsteveschool.com.ng/api/admin/health` as admin.
   - Verify reconciled payments and student records are visible and accurate.
