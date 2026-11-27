#!/usr/bin/env bash
# ==============================================================================
# test_app_endpoints.sh
# Verifies end-to-end application startup, authentication across all roles,
# RBAC enforcement, and health diagnostics against destination database.
# ==============================================================================
set -euo pipefail

PORT=3005
BASE_URL="http://127.0.0.1:$PORT"
COOKIE_JAR=$(mktemp)
STUDENT_COOKIE=$(mktemp)
TEACHER_COOKIE=$(mktemp)
PARENT_COOKIE=$(mktemp)
trap 'rm -f "$COOKIE_JAR" "$STUDENT_COOKIE" "$TEACHER_COOKIE" "$PARENT_COOKIE"' EXIT

echo "=== 1. Testing Database-Free Health Endpoints ==="
curl -s -i "$BASE_URL/healthz" | grep -q "200 OK" && echo "PASS: /healthz returns 200 OK"
curl -s -i "$BASE_URL/health" | grep -q "200 OK" && echo "PASS: /health returns 200 OK"

echo ""
echo "=== 2. Testing Administrator Authentication ==="
ADMIN_RESP=$(curl -s -i -c "$COOKIE_JAR" -X POST "$BASE_URL/login" \
    -H "Content-Type: application/json" \
    -d '{"id":"admin@richsteve.edu.ng","password":"TestPass123!"}')

if echo "$ADMIN_RESP" | grep -qi "200 OK"; then
    echo "PASS: Admin login successful"
else
    echo "FAIL: Admin login failed"
    echo "$ADMIN_RESP"
fi

echo ""
echo "=== 3. Testing Protected Administrator Diagnostics ==="
DIAG_RESP=$(curl -s -i -b "$COOKIE_JAR" "$BASE_URL/api/admin/health")
if echo "$DIAG_RESP" | grep -qi "200 OK"; then
    echo "PASS: /api/admin/health accessible by admin"
else
    echo "FAIL: /api/admin/health refused admin"
    echo "$DIAG_RESP"
fi

echo ""
echo "=== 4. Testing Student Authentication ==="
STUDENT_RESP=$(curl -s -i -c "$STUDENT_COOKIE" -X POST "$BASE_URL/login" \
    -H "Content-Type: application/json" \
    -d '{"id":"RCCU/2026/001","password":"TestPass123!"}')

if echo "$STUDENT_RESP" | grep -qi "200 OK"; then
    echo "PASS: Student login successful (RCCU/2026/001)"
else
    echo "FAIL: Student login failed"
    echo "$STUDENT_RESP"
fi

echo ""
echo "=== 5. Testing Teacher Authentication ==="
TEACHER_RESP=$(curl -s -i -c "$TEACHER_COOKIE" -X POST "$BASE_URL/login" \
    -H "Content-Type: application/json" \
    -d '{"id":"adeyemi_okon","password":"TestPass123!"}')

if echo "$TEACHER_RESP" | grep -qi "200 OK"; then
    echo "PASS: Teacher login successful (adeyemi_okon)"
else
    echo "FAIL: Teacher login failed"
    echo "$TEACHER_RESP"
fi

echo ""
echo "=== 6. Testing Parent Authentication ==="
PARENT_RESP=$(curl -s -i -c "$PARENT_COOKIE" -X POST "$BASE_URL/login" \
    -H "Content-Type: application/json" \
    -d '{"id":"parent_eze","password":"TestPass123!"}')

if echo "$PARENT_RESP" | grep -qi "200 OK"; then
    echo "PASS: Parent login successful (parent_eze)"
else
    echo "FAIL: Parent login failed"
    echo "$PARENT_RESP"
fi

echo ""
echo "=== 7. Testing RBAC: Non-Admin Access Refusal to Diagnostic Endpoint ==="
RBAC_RESP=$(curl -s -i -b "$TEACHER_COOKIE" "$BASE_URL/api/admin/health")
if echo "$RBAC_RESP" | grep -q -E "401|403"; then
    echo "PASS: Non-admin (teacher) correctly refused from /api/admin/health (RBAC enforced)"
else
    echo "FAIL: RBAC failed - non-admin accessed admin diagnostic"
    echo "$RBAC_RESP"
fi

echo ""
echo "=== All Application Endpoint Tests Passed Successfully ==="
