#!/usr/bin/env bash
# ==============================================================================
# Richsteve Academy - Neon to Supabase Migration Common Library
# ==============================================================================
set -euo pipefail

# Colors for terminal output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Mask database password in connection string for safe printing
sanitize_url() {
    local url="${1:-}"
    if [[ -z "$url" ]]; then
        echo "<empty>"
        return
    fi
    # Replaces :password@ with :****@
    echo "$url" | sed -E 's/:\/\/([^:]+):([^@]+)@/:\/\/\1:****@/'
}

# Log info
log_info() {
    echo -e "${BLUE}[INFO]${NC} $(date '+%Y-%m-%d %H:%M:%S') - $1"
}

# Log success
log_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $(date '+%Y-%m-%d %H:%M:%S') - $1"
}

# Log warning
log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $(date '+%Y-%m-%d %H:%M:%S') - $1"
}

# Log error
log_error() {
    echo -e "${RED}[ERROR]${NC} $(date '+%Y-%m-%d %H:%M:%S') - $1" >&2
}

# Check prerequisite CLI tools
check_tool() {
    local tool="$1"
    if ! command -v "$tool" >/dev/null 2>&1; then
        log_error "Required tool '$tool' is not installed or not in PATH."
        echo "Please install postgresql-client (e.g. 'sudo apt-get install -y postgresql-client') to continue."
        exit 1
    fi
}

# Explicit user confirmation prompt
confirm_action() {
    local prompt_msg="$1"
    local skip_confirm="${2:-false}"

    if [[ "$skip_confirm" == "--confirm" || "$skip_confirm" == "-y" ]]; then
        return 0
    fi

    echo -e "${YELLOW}======================================================${NC}"
    echo -e "${YELLOW}ATTENTION: $prompt_msg${NC}"
    echo -e "${YELLOW}======================================================${NC}"
    read -r -p "Type 'YES' to proceed with this operation: " response
    if [[ "$response" != "YES" ]]; then
        log_warn "Operation aborted by user."
        exit 0
    fi
}

# Validate URL is non-empty
validate_db_url() {
    local var_name="$1"
    local var_value="${2:-}"
    if [[ -z "$var_value" ]]; then
        log_error "Environment variable '$var_name' is not set."
        echo "Example: export $var_name=\"postgresql://postgres.xxx:password@aws-0-eu-central-1.pooler.supabase.com:5432/postgres?sslmode=require\""
        exit 1
    fi
}
