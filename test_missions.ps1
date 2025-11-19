# =====================================================
# Mission Control – Automated Tests (PowerShell Version)
# =====================================================

$baseUrl = "http://localhost:8000"

Write-Host "=== Mission Control Automated Test Suite ===" -ForegroundColor Cyan

# ------------------------------
# Function: Get mission status
# ------------------------------
function Get-MissionStatus($missionId) {
    try {
        $response = Invoke-RestMethod -Method GET -Uri "$baseUrl/missions/$missionId"
        return $response.status
    }
    catch {
        return "UNKNOWN"
    }
}

# ------------------------------
# Test 1 - Single Mission Flow
# ------------------------------
function Test-SingleMission {
    Write-Host "`n=== Running Single Mission Test ===" -ForegroundColor Yellow

    $body = '{"objective":"Single mission test"}'
    $result = Invoke-RestMethod -Method POST -Uri "$baseUrl/missions" -Body $body -ContentType "application/json"

    $missionId = $result.mission_id
    Write-Host "Mission created: $missionId (QUEUED)"

    while ($true) {
        Start-Sleep -Seconds 2

        $status = Get-MissionStatus $missionId
        Write-Host "Status: $status"

        if ($status -eq "COMPLETED" -or $status -eq "FAILED") {
            Write-Host "Final Status: $status" -ForegroundColor Green
            break
        }
    }
}

# ------------------------------
# Test 2 - Concurrency Test
# ------------------------------
function Test-Concurrency {
    Write-Host "`n=== Running Concurrency Test ===" -ForegroundColor Yellow

    $missionIds = @()

    # Create 5 missions quickly
    for ($i = 1; $i -le 5; $i++) {
        $body = '{"objective":"Concurrent Test"}'
        $res = Invoke-RestMethod -Method POST -Uri "$baseUrl/missions" -Body $body -ContentType "application/json"
        $missionIds += $res.mission_id
        Write-Host "Mission $i → $($res.mission_id)"
    }

    Write-Host "`nTracking mission statuses..." -ForegroundColor Cyan

    $completed = 0
    while ($completed -lt 5) {
        Start-Sleep -Seconds 2

        foreach ($mid in $missionIds) {
            $status = Get-MissionStatus $mid
            Write-Host "$mid → $status"

            if ($status -eq "COMPLETED" -or $status -eq "FAILED") {
                $completed++
                $missionIds = $missionIds | Where-Object { $_ -ne $mid }
            }
        }
    }

    Write-Host "All missions completed." -ForegroundColor Green
}

# ------------------------------
# Test 3 - Token Refresh Test
# ------------------------------
function Test-TokenRefresh {
    Write-Host "`n=== Running Token Refresh Test ===" -ForegroundColor Yellow
    Write-Host "Waiting 40 seconds to force token expiry..."

    Start-Sleep -Seconds 40

    # Create a mission AFTER token expires
    $body = '{"objective":"Token refresh test"}'
    $res = Invoke-RestMethod -Method POST -Uri "$baseUrl/missions" -Body $body -ContentType "application/json"
    
    Write-Host "Mission Created After Token Expiry: $($res.mission_id)"

    $missionId = $res.mission_id

    while ($true) {
        Start-Sleep -Seconds 3
        $status = Get-MissionStatus $missionId
        Write-Host "Status → $status"

        if ($status -eq "COMPLETED" -or $status -eq "FAILED") {
            Write-Host "Token refresh test completed." -ForegroundColor Green
            break
        }
    }
}

# ------------------------------
# Run all tests
# ------------------------------
Test-SingleMission
Test-Concurrency
Test-TokenRefresh

Write-Host "`n=== All Tests Completed ===" -ForegroundColor Cyan
