#!/usr/bin/env bash
# Walks through the weekly-assignment flow against a freshly started server.
# Needs curl and jq.
set -euo pipefail
BASE=${BASE:-http://127.0.0.1:8080}
ADMIN=${STUDYHUB_ADMIN_TOKEN:?set STUDYHUB_ADMIN_TOKEN}
call() { # token method path [json]
  curl -fsS -X "$2" "$BASE$3" -H "Authorization: Bearer $1" ${4:+-d "$4"}
}
mentor=$(call "$ADMIN" POST /users '{"name":"Mina","role":"mentor"}')
student=$(call "$ADMIN" POST /users '{"name":"Sol","role":"student"}')
MT=$(jq -r .token <<<"$mentor"); ST=$(jq -r .token <<<"$student")
course=$(call "$ADMIN" POST /courses '{"title":"Korean 1"}' | jq .id)
group=$(call "$ADMIN" POST "/courses/$course/groups" '{"name":"Evening"}' | jq .id)
for u in "$mentor" "$student"; do
  call "$ADMIN" POST "/groups/$group/members" "{\"user_id\":$(jq .user.id <<<"$u")}" >/dev/null
done
due=$(date -u -d '+7 days' +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -v+7d +%Y-%m-%dT%H:%M:%SZ)
hw=$(call "$MT" POST "/groups/$group/assignments" "{\"title\":\"Hangul practice\",\"due_at\":\"$due\"}" | jq .id)
sub=$(call "$ST" PUT "/assignments/$hw/submission" '{"content":"안녕하세요"}' | jq .id)
call "$MT" POST "/submissions/$sub/review" '{"version":1,"status":"approved","feedback":"잘했어요"}' | jq .
call "$ST" GET "/students/$(jq .user.id <<<"$student")/progress" | jq .
call "$ADMIN" GET /admin/report | jq .
