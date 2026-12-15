#!/bin/bash

# Debug API Testing Script for Station Node
# Usage: ./test_debug_api.sh [API_URL]

set -e

API_URL="${1:-http://localhost:8080}"
BOLD='\033[1m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m' # No Color

echo -e "${BOLD}=== Station Node Debug API Test Suite ===${NC}\n"
echo -e "API URL: ${YELLOW}${API_URL}${NC}\n"

# Check if API is available
check_api() {
    echo -e "${BOLD}🔍 Checking API availability...${NC}"
    if curl -s -f "${API_URL}/debug/health" > /dev/null 2>&1; then
        echo -e "${GREEN}✓ API is available${NC}\n"
        return 0
    else
        echo -e "${RED}✗ API is not available. Is station-node running?${NC}"
        echo -e "  Try: go run cmd/main.go\n"
        exit 1
    fi
}

# Test health endpoint
test_health() {
    echo -e "${BOLD}🏥 Testing Health Check...${NC}"
    response=$(curl -s "${API_URL}/debug/health")
    echo "$response" | jq .
    
    status=$(echo "$response" | jq -r '.status')
    if [ "$status" = "healthy" ]; then
        echo -e "${GREEN}✓ Health check passed${NC}\n"
    else
        echo -e "${RED}✗ Health check failed${NC}\n"
    fi
}

# Test monitoring
test_monitoring() {
    echo -e "${BOLD}📊 Testing Monitoring...${NC}"
    response=$(curl -s "${API_URL}/debug/monitoring/current")
    echo "$response" | jq .
    
    echo -e "${GREEN}✓ Monitoring data retrieved${NC}\n"
}

# Test scanner games
test_scanner_games() {
    echo -e "${BOLD}🎮 Testing Scanner - Games List...${NC}"
    response=$(curl -s "${API_URL}/debug/scanner/games")
    echo "$response" | jq .
    
    count=$(echo "$response" | jq -r '.count')
    echo -e "${GREEN}✓ Found ${count} games${NC}\n"
}

# Test scanner hash
test_scanner_hash() {
    echo -e "${BOLD}🔐 Testing Scanner - Library Hash...${NC}"
    response=$(curl -s "${API_URL}/debug/scanner/hash")
    echo "$response" | jq .
    
    hash=$(echo "$response" | jq -r '.data.hash')
    echo -e "${GREEN}✓ Library hash: ${hash}${NC}\n"
}

# Test scanner trigger
test_scanner_trigger() {
    echo -e "${BOLD}⚡ Testing Scanner - Trigger Scan...${NC}"
    response=$(curl -s -X POST "${API_URL}/debug/scanner/trigger" \
        -H "Content-Type: application/json" \
        -d '{"force": true}')
    echo "$response" | jq .
    
    success=$(echo "$response" | jq -r '.success')
    if [ "$success" = "true" ]; then
        echo -e "${GREEN}✓ Scan triggered successfully${NC}\n"
    else
        echo -e "${YELLOW}⚠ Scan trigger status unclear${NC}\n"
    fi
}

# Main test execution
main() {
    # Check dependencies
    if ! command -v jq &> /dev/null; then
        echo -e "${RED}Error: jq is not installed. Please install it first.${NC}"
        echo -e "  Ubuntu/Debian: sudo apt-get install jq"
        echo -e "  macOS: brew install jq"
        exit 1
    fi

    check_api

    # Run all tests
    test_health
    test_monitoring
    test_scanner_games
    test_scanner_hash
    test_scanner_trigger

    echo -e "${BOLD}${GREEN}=== All tests completed! ===${NC}\n"
}

# Run main function
main
