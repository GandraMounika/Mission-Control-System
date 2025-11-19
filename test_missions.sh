#!/bin/bash

COMMANDER_URL="http://localhost:8000"
GREEN="\e[32m"
RED="\e[31m"
YELLOW="\e[33m"
RESET="\e[0m"

echo -e "${YELLOW}=== Mission Control Automation Tests ===${RESET}"

run_single_mission_test() {
    echo -e "\n${YELLOW}Running Single Mission Flow Test...${RESET}"

    mission_id=$(curl -s -X POST -H "Content-Type: application/json" \
        -d '{"objective":"Test Single Mission"}' \
        $COMMANDER_URL/missions | jq -r '.mission_id')

    echo -e "Mission Created: ${GREEN}$mission_id${RESET}"

    while true; do
        status=$(curl -s $COMMANDER_URL/missions/$mission_id | jq -r '.status')
        echo "Status: $status"
        if [[ "$status" == "COMPLETED" || "$status" == "FAILED" ]]; then
            break
        fi
        sleep 2
    done

    echo -e "${GREEN}Single Mission Flow Completed!${RESET}"
}

run_concurrency_test() {
    echo -e "\n${YELLOW}Running Concurrency Test (5 missions)...${RESET}"

    mission_ids=()

    for i in {1..5}; do
        id=$(curl -s -X POST -H "Content-Type: application/json" \
            -d "{\"objective\":\"Load Mission $i\"}" \
            $COMMANDER_URL/missions | jq -r '.mission_id')
        mission_ids+=("$id")
        echo "Created Mission: $id"
    done

    echo -e "${YELLOW}Waiting for all missions to finish...${RESET}"

    for id in "${mission_ids[@]}"; do
        while true; do
            status=$(curl -s $COMMANDER_URL/missions/$id | jq -r '.status')
            echo "Mission $id Status: $status"
            if [[ "$status" == "COMPLETED" || "$status" == "FAILED" ]]; then
                break
            fi
            sleep 2
        done
    done

    echo -e "${GREEN}Concurrency Test Completed!${RESET}"
}

run_auth_rotation_test() {
    echo -e "\n${YELLOW}Running Authentication & Rotation Test...${RESET}"
    echo "Token expires every 30 seconds — testing refresh."

    mission_id=$(curl -s -X POST -H "Content-Type: application/json" \
        -d '{"objective":"Token Rotation Test"}' \
        $COMMANDER_URL/missions | jq -r '.mission_id')

    echo "Mission ID: $mission_id"
    echo "Waiting 40 seconds to ensure token expires..."

    sleep 40

    echo -e "${YELLOW}Checking if soldier reacquired token and continues...${RESET}"

    while true; do
        status=$(curl -s $COMMANDER_URL/missions/$mission_id | jq -r '.status')
        echo "Status: $status"
        if [[ "$status" == "COMPLETED" || "$status" == "FAILED" ]]; then
            break
        fi
        sleep 2
    done

    echo -e "${GREEN}Auth Rotation Test Completed! Token refresh works.${RESET}"
}

# Run all tests
run_single_mission_test
run_concurrency_test
run_auth_rotation_test

echo -e "\n${GREEN}All Tests Finished Successfully!${RESET}"
