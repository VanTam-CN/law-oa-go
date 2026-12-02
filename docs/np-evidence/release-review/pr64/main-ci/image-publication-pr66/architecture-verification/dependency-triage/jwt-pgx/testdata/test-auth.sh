#!/bin/bash
set -eu
w=$1; location=$2; label=$3
cd "$location"
export GOTOOLCHAIN=go1.25.14
go test -mod=readonly -count=1 -json ./internal/auth ./internal/handlers ./internal/middleware -run '^(TestAuthHandler_Login|TestAuthHandler_Logout|TestAdminCanRevokeAnotherUsersTokens|TestNonAdminCannotRevokeAnotherUsersTokens|TestTokenSessionStoreLifecycle|TestSessionBackedTokenCarriesTopLevelAuthClaims|TestSingleLogoutDoesNotRevokeNewConcurrentSession|TestUserLevelRevocationDoesNotRevokeLaterSession|TestTokenManagerRefreshRotatesDurableSession|TestTokenManagerRefreshRejectsConcurrentReplay|TestDurableSessionCheckerRejectsRevokedSessionWithoutRedis|TestTokenManager_VerifyToken|TestAuthMiddleware)$' > "$w/$label-auth.jsonl" 2>"$w/$label-auth.err"
