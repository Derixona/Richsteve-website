package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"school-backend/database"
	"strings"
	"time"
)

type AuditReport struct {
	Timestamp          time.Time              `json:"timestamp"`
	ServerVersion      string                 `json:"server_version"`
	CurrentDatabase    string                 `json:"current_database"`
	CurrentUser        string                 `json:"current_user"`
	IsSuperuser        bool                   `json:"is_superuser"`
	TLSActive          bool                   `json:"tls_active"`
	AppliedMigrations  []MigrationInfo        `json:"applied_migrations"`
	PendingMigrations  []string               `json:"pending_migrations"`
	ChecksumMismatches []string               `json:"checksum_mismatches"`
	Tables             []TableInfo            `json:"tables"`
	ForeignKeys        []ForeignKeyInfo       `json:"foreign_keys"`
	Indexes            []IndexInfo            `json:"indexes"`
	RLSStatus          []RLSInfo              `json:"rls_status"`
	RolePermissions    []PermissionInfo       `json:"role_permissions"`
	AcademicConfig     AcademicConfigInfo     `json:"academic_config"`
	AdminAccountInfo   AdminAccountSummary    `json:"admin_account_info"`
}

type MigrationInfo struct {
	Version   string    `json:"version"`
	AppliedAt time.Time `json:"applied_at"`
}

type TableInfo struct {
	Schema   string `json:"schema"`
	Name     string `json:"name"`
	RowCount int64  `json:"row_count"`
}

type ForeignKeyInfo struct {
	ConstraintName string `json:"constraint_name"`
	Table          string `json:"table"`
	Column         string `json:"column"`
	ForeignTable   string `json:"foreign_table"`
	ForeignColumn  string `json:"foreign_column"`
	OnDelete       string `json:"on_delete"`
	OnUpdate       string `json:"on_update"`
}

type IndexInfo struct {
	Table     string `json:"table"`
	IndexName string `json:"index_name"`
	IsUnique  bool   `json:"is_unique"`
	Def       string `json:"def"`
}

type RLSInfo struct {
	Table       string `json:"table"`
	RLSEnabled  bool   `json:"rls_enabled"`
	PolicyCount int    `json:"policy_count"`
}

type PermissionInfo struct {
	Table      string `json:"table"`
	Grantee    string `json:"grantee"`
	Privileges string `json:"privileges"`
}

type AcademicConfigInfo struct {
	ActiveSessions int      `json:"active_sessions"`
	ActiveTerms    int      `json:"active_terms"`
	Classes        []string `json:"classes"`
	FeeStructures  int      `json:"fee_structures_count"`
}

type AdminAccountSummary struct {
	TotalAdmins   int  `json:"total_admins"`
	HasActiveAdmin bool `json:"has_active_admin"`
}

func main() {
	db, err := database.OpenRuntimeDB()
	if err != nil {
		log.Fatalf("OpenRuntimeDB failed: %v", err)
	}
	defer db.Close()

	report := AuditReport{
		Timestamp: time.Now(),
	}

	// 1. Connection & Server Info
	_ = db.QueryRow("SELECT version()").Scan(&report.ServerVersion)
	_ = db.QueryRow("SELECT current_database()").Scan(&report.CurrentDatabase)
	_ = db.QueryRow("SELECT current_user").Scan(&report.CurrentUser)
	_ = db.QueryRow("SELECT usesuper FROM pg_user WHERE usename = current_user").Scan(&report.IsSuperuser)

	var sslStatus string
	_ = db.QueryRow("SELECT ssl FROM pg_stat_ssl WHERE pid = pg_backend_pid()").Scan(&sslStatus)
	report.TLSActive = sslStatus == "t" || sslStatus == "true"

	// 2. Migrations Audit
	rows, err := db.Query("SELECT version, applied_at FROM schema_migrations ORDER BY version")
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var m MigrationInfo
			if err := rows.Scan(&m.Version, &m.AppliedAt); err == nil {
				report.AppliedMigrations = append(report.AppliedMigrations, m)
			}
		}
	}

	// Check files on disk and calculate SHA256 checksums
	files, _ := filepath.Glob("migrations/*.sql")
	appliedMap := make(map[string]bool)
	for _, m := range report.AppliedMigrations {
		appliedMap[m.Version] = true
	}

	for _, f := range files {
		base := filepath.Base(f)
		ver := strings.Split(base, "_")[0]
		if !appliedMap[ver] && !appliedMap[base] {
			report.PendingMigrations = append(report.PendingMigrations, base)
		}
		// Calculate sha256 checksum
		content, err := os.ReadFile(f)
		if err == nil {
			h := sha256.Sum256(content)
			hashHex := hex.EncodeToString(h[:])
			// Check if schema_migrations table has checksum column
			var storedChecksum sql.NullString
			_ = db.QueryRow("SELECT checksum FROM schema_migrations WHERE version LIKE $1", ver+"%").Scan(&storedChecksum)
			if storedChecksum.Valid && storedChecksum.String != hashHex {
				report.ChecksumMismatches = append(report.ChecksumMismatches, fmt.Sprintf("%s: disk=%s db=%s", base, hashHex, storedChecksum.String))
			}
		}
	}

	// 3. Table Audit & Row Counts
	tRows, err := db.Query(`
		SELECT table_schema, table_name 
		FROM information_schema.tables 
		WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
		ORDER BY table_name
	`)
	if err == nil {
		defer tRows.Close()
		for tRows.Next() {
			var t TableInfo
			if err := tRows.Scan(&t.Schema, &t.Name); err == nil {
				var count int64
				q := fmt.Sprintf("SELECT COUNT(*) FROM %q.%q", t.Schema, t.Name)
				_ = db.QueryRow(q).Scan(&count)
				t.RowCount = count
				report.Tables = append(report.Tables, t)
			}
		}
	}

	// 4. Foreign Keys
	fkRows, err := db.Query(`
		SELECT
			tc.constraint_name,
			tc.table_name,
			kcu.column_name,
			ccu.table_name AS foreign_table_name,
			ccu.column_name AS foreign_column_name,
			rc.delete_rule,
			rc.update_rule
		FROM information_schema.table_constraints AS tc
		JOIN information_schema.key_column_usage AS kcu
			ON tc.constraint_name = kcu.constraint_name
			AND tc.table_schema = kcu.table_schema
		JOIN information_schema.constraint_column_usage AS ccu
			ON ccu.constraint_name = tc.constraint_name
			AND ccu.table_schema = tc.table_schema
		JOIN information_schema.referential_constraints AS rc
			ON rc.constraint_name = tc.constraint_name
		WHERE tc.constraint_type = 'FOREIGN KEY' AND tc.table_schema = 'public'
		ORDER BY tc.table_name, tc.constraint_name
	`)
	if err == nil {
		defer fkRows.Close()
		for fkRows.Next() {
			var fk ForeignKeyInfo
			if err := fkRows.Scan(&fk.ConstraintName, &fk.Table, &fk.Column, &fk.ForeignTable, &fk.ForeignColumn, &fk.OnDelete, &fk.OnUpdate); err == nil {
				report.ForeignKeys = append(report.ForeignKeys, fk)
			}
		}
	}

	// 5. Indexes
	idxRows, err := db.Query(`
		SELECT tablename, indexname, indisunique, indexdef
		FROM pg_indexes
		JOIN pg_index ON pg_index.indexrelid = (pg_indexes.schemaname || '.' || pg_indexes.indexname)::regclass
		WHERE schemaname = 'public'
		ORDER BY tablename, indexname
	`)
	if err == nil {
		defer idxRows.Close()
		for idxRows.Next() {
			var idx IndexInfo
			if err := idxRows.Scan(&idx.Table, &idx.IndexName, &idx.IsUnique, &idx.Def); err == nil {
				report.Indexes = append(report.Indexes, idx)
			}
		}
	}

	// 6. RLS Status
	rlsRows, err := db.Query(`
		SELECT tablename, rowsecurity 
		FROM pg_tables 
		WHERE schemaname = 'public' 
		ORDER BY tablename
	`)
	if err == nil {
		defer rlsRows.Close()
		for rlsRows.Next() {
			var r RLSInfo
			if err := rlsRows.Scan(&r.Table, &r.RLSEnabled); err == nil {
				_ = db.QueryRow("SELECT COUNT(*) FROM pg_policies WHERE schemaname = 'public' AND tablename = $1", r.Table).Scan(&r.PolicyCount)
				report.RLSStatus = append(report.RLSStatus, r)
			}
		}
	}

	// 7. Role Permissions for PostgREST roles (anon, authenticated, public)
	permRows, err := db.Query(`
		SELECT table_name, grantee, string_agg(privilege_type, ', ') AS privs
		FROM information_schema.role_table_grants
		WHERE table_schema = 'public' AND grantee IN ('anon', 'authenticated', 'public')
		GROUP BY table_name, grantee
		ORDER BY table_name, grantee
	`)
	if err == nil {
		defer permRows.Close()
		for permRows.Next() {
			var p PermissionInfo
			if err := permRows.Scan(&p.Table, &p.Grantee, &p.Privileges); err == nil {
				report.RolePermissions = append(report.RolePermissions, p)
			}
		}
	}

	// 8. Academic Config
	_ = db.QueryRow("SELECT COUNT(*) FROM academic_sessions WHERE status = 'active'").Scan(&report.AcademicConfig.ActiveSessions)
	_ = db.QueryRow("SELECT COUNT(*) FROM terms WHERE status = 'active'").Scan(&report.AcademicConfig.ActiveTerms)
	_ = db.QueryRow("SELECT COUNT(*) FROM fee_structures").Scan(&report.AcademicConfig.FeeStructures)

	cRows, err := db.Query("SELECT name FROM classes ORDER BY name")
	if err == nil {
		defer cRows.Close()
		for cRows.Next() {
			var cName string
			if err := cRows.Scan(&cName); err == nil {
				report.AcademicConfig.Classes = append(report.AcademicConfig.Classes, cName)
			}
		}
	}

	// 9. Admin Account Info
	_ = db.QueryRow("SELECT COUNT(*) FROM users WHERE role = 'admin'").Scan(&report.AdminAccountInfo.TotalAdmins)
	var activeCount int
	_ = db.QueryRow("SELECT COUNT(*) FROM users WHERE role = 'admin' AND is_active = true").Scan(&activeCount)
	report.AdminAccountInfo.HasActiveAdmin = activeCount > 0

	out, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		log.Fatalf("json marshal: %v", err)
	}

	outFile := "../database-audit-reports/supabase_production_audit.json"
	_ = os.MkdirAll("../database-audit-reports", 0755)
	if err := os.WriteFile(outFile, out, 0644); err != nil {
		log.Fatalf("write file: %v", err)
	}
	fmt.Printf("Audit written successfully to %s\n", outFile)
	fmt.Printf("Applied migrations: %d\n", len(report.AppliedMigrations))
	fmt.Printf("Pending migrations: %v\n", report.PendingMigrations)
	fmt.Printf("Tables in public schema: %d\n", len(report.Tables))
	fmt.Printf("Foreign keys: %d, Indexes: %d\n", len(report.ForeignKeys), len(report.Indexes))
	fmt.Printf("Total admin accounts: %d (Active: %v)\n", report.AdminAccountInfo.TotalAdmins, report.AdminAccountInfo.HasActiveAdmin)
	fmt.Printf("Active academic sessions: %d, Active terms: %d\n", report.AcademicConfig.ActiveSessions, report.AcademicConfig.ActiveTerms)
}
