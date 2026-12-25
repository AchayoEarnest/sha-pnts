#!/usr/bin/env bash
# Checks the main workflow against a running LOCAL system. Creates one made-up patient.
set -euo pipefail
api=http://localhost:8080/api/v1
login() { curl -sf $api/auth/login -d "{\"username\":\"$1\",\"password\":\"DevOnly#2026\"}" | sed 's/.*"token":"\([^"]*\)".*/\1/'; }
clerk=$(login clerk); officer=$(login officer); id=SMOKE-$(date +%s)
out=$(curl -sf $api/admissions -H "Authorization: Bearer $clerk" -d "{\"patient_number\":\"$id\",\"admission_number\":\"$id\",\"first_name\":\"Test\",\"last_name\":\"Patient\",\"phone\":\"0700000000\",\"department\":\"Medical\",\"preference\":\"SHA\",\"sms_consent\":false}")
ref=$(echo "$out" | sed 's/.*"referral_reference":"\([^"]*\)".*/\1/')
echo "PASS registration: $ref"
curl -sf $api/sha/referrals -H "Authorization: Bearer $officer" | grep -q "$ref" && echo "PASS referral reached the SHA desk"
code=$(curl -s -o /dev/null -w '%{http_code}' $api/sha/referrals -H "Authorization: Bearer $clerk")
[ "$code" = 403 ] && echo "PASS clerk cannot open the SHA queue"
