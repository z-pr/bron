# Session listing and the pagination that used to panic the server.

POST {{USERS_URL}}/auth/register
Content-Type: application/json
{
  "name": "Sessions Test",
  "email": "sessions@example.com",
  "phone_number": "9162220001",
  "password": "correcthorse"
}

HTTP 200
[Captures]
access_token: jsonpath "$.access_token"


POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "sessions@example.com",
  "password": "correcthorse"
}

HTTP 200


POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "sessions@example.com",
  "password": "correcthorse"
}

HTTP 200


# --- listing ------------------------------------------------------------------
# Without parameters this used to answer 200 with an empty body and no
# Content-Type, because limit and offset were joined with || instead of &&.

GET {{USERS_URL}}/me/sessions
Authorization: Bearer {{access_token}}

HTTP 200
[Captures]
newest_id: jsonpath "$[0].id"
[Asserts]
header "Content-Type" contains "application/json"
jsonpath "$" count == 3
jsonpath "$[0].id" exists
jsonpath "$[0].created_at" exists
jsonpath "$[0].expires_at" exists
# The client IP the session was created from.
jsonpath "$[0].ip" == "127.0.0.1"
# The token hash is a credential and must never be listed.
body not contains "token_hash"


# limit alone must not demand an offset.

GET {{USERS_URL}}/me/sessions?limit=5
Authorization: Bearer {{access_token}}

HTTP 200
[Asserts]
jsonpath "$" count == 3


GET {{USERS_URL}}/me/sessions?limit=2
Authorization: Bearer {{access_token}}

HTTP 200
[Captures]
page1_second: jsonpath "$[1].id"
[Asserts]
jsonpath "$" count == 2


# The second page starts where the first ended: OFFSET/LIMIT is only meaningful
# with the ORDER BY that was added alongside it.

GET {{USERS_URL}}/me/sessions?limit=2&offset=1
Authorization: Bearer {{access_token}}

HTTP 200
[Asserts]
jsonpath "$" count == 2
jsonpath "$[0].id" == "{{page1_second}}"


# The newest session stays first across requests, which is what makes the
# OFFSET/LIMIT pages above meaningful. Strict newest-first ordering is asserted
# where it is produced, in TestGetUserSessionsPurgeOrdersNewestFirst.

GET {{USERS_URL}}/me/sessions?limit=3
Authorization: Bearer {{access_token}}

HTTP 200
[Captures]
second_id: jsonpath "$[1].id"
[Asserts]
jsonpath "$" count == 3
jsonpath "$[0].id" == "{{newest_id}}"
jsonpath "$[0].id" != "{{second_id}}"


# --- pagination errors --------------------------------------------------------

GET {{USERS_URL}}/me/sessions?limit=abc
Authorization: Bearer {{access_token}}

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].field" == "limit"
jsonpath "$.error.fields[0].code" == "invalid_number"


GET {{USERS_URL}}/me/sessions?limit=0
Authorization: Bearer {{access_token}}

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].code" == "too_small"


GET {{USERS_URL}}/me/sessions?limit=-5
Authorization: Bearer {{access_token}}

HTTP 400


GET {{USERS_URL}}/me/sessions?offset=nope
Authorization: Bearer {{access_token}}

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].field" == "offset"


# --- the values that used to take the process down ----------------------------
# make([]SessionList, 0, limit) with a client-supplied limit panicked with
# "makeslice: cap out of range"; 100000000 reserved gigabytes of address space.
# Both are clamped now, and the server must still answer afterwards.

GET {{USERS_URL}}/me/sessions?limit=18446744073709551615
Authorization: Bearer {{access_token}}

HTTP 200
[Asserts]
jsonpath "$" count == 3


GET {{USERS_URL}}/me/sessions?limit=100000000
Authorization: Bearer {{access_token}}

HTTP 200


GET {{BASE_URL}}/healthz

HTTP 200


# --- single session by id -----------------------------------------------------

GET {{USERS_URL}}/me/sessions?id={{newest_id}}
Authorization: Bearer {{access_token}}

HTTP 200
[Asserts]
jsonpath "$.id" == "{{newest_id}}"
jsonpath "$.ip" == "127.0.0.1"
jsonpath "$.expires_at" exists


GET {{USERS_URL}}/me/sessions?id=not-a-uuid
Authorization: Bearer {{access_token}}

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].field" == "id"
jsonpath "$.error.fields[0].code" == "invalid_uuid"


# A well-formed but unknown id is a missing session, not a silent empty 200.

GET {{USERS_URL}}/me/sessions?id=00000000-0000-0000-0000-000000000000
Authorization: Bearer {{access_token}}

HTTP 404
[Asserts]
jsonpath "$.error.code" == "session_not_found"


GET {{USERS_URL}}/me/sessions?id={{newest_id}}&limit=5
Authorization: Bearer {{access_token}}

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].code" == "conflicting_params"


# Without a token the whole subtree is closed.

GET {{USERS_URL}}/me/sessions

HTTP 401
