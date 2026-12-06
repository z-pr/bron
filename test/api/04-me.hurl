# Profile: the /me surface.

POST {{USERS_URL}}/auth/register
Content-Type: application/json
{
  "name": "Profile Test",
  "email": "me@example.com",
  "phone_number": "9164440001",
  "password": "correcthorse"
}

HTTP 200
[Captures]
access_token: jsonpath "$.access_token"


POST {{USERS_URL}}/auth/register
Content-Type: application/json
{
  "name": "Other User",
  "email": "other@example.com",
  "phone_number": "9164440002",
  "password": "correcthorse"
}

HTTP 200


# --- authentication -----------------------------------------------------------

GET {{USERS_URL}}/me

HTTP 401
[Asserts]
header "WWW-Authenticate" contains "Bearer"


GET {{USERS_URL}}/me
Authorization: Bearer not.a.jwt

HTTP 401


# --- read ---------------------------------------------------------------------
# Was 302 Found, which loses the body in most HTTP clients.

GET {{USERS_URL}}/me
Authorization: Bearer {{access_token}}

HTTP 200
[Asserts]
header "Content-Type" contains "application/json"
jsonpath "$.email" == "me@example.com"
jsonpath "$.phone_number" == "9164440001"
jsonpath "$.name" == "Profile Test"
jsonpath "$.id" exists
jsonpath "$.created_at" exists
# The trigger must keep this fresh; it used to stay null forever.
jsonpath "$.updated_at" exists
# The password hash is never part of a profile read.
jsonpath "$.password_hash" not exists
body not contains "argon2"


# --- update -------------------------------------------------------------------

PUT {{USERS_URL}}/me
Authorization: Bearer {{access_token}}
Content-Type: application/json
{
  "name": "  Petr    Ilich ",
  "email": "  PETR@Example.COM ",
  "phone_number": "8 (916) 444-00-99"
}

HTTP 204


GET {{USERS_URL}}/me
Authorization: Bearer {{access_token}}

HTTP 200
[Asserts]
jsonpath "$.name" == "Petr Ilich"
jsonpath "$.email" == "petr@example.com"
jsonpath "$.phone_number" == "9164440099"


# A partial update must leave the other columns alone.

PUT {{USERS_URL}}/me
Authorization: Bearer {{access_token}}
Content-Type: application/json
{
  "name": "Petr Ilich Ch."
}

HTTP 204


GET {{USERS_URL}}/me
Authorization: Bearer {{access_token}}

HTTP 200
[Asserts]
jsonpath "$.name" == "Petr Ilich Ch."
jsonpath "$.email" == "petr@example.com"
jsonpath "$.phone_number" == "9164440099"


# --- update errors ------------------------------------------------------------

PUT {{USERS_URL}}/me
Authorization: Bearer {{access_token}}
Content-Type: application/json
{}

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].code" == "empty_update"


PUT {{USERS_URL}}/me
Authorization: Bearer {{access_token}}
Content-Type: application/json
{
  "name": "A",
  "email": "nope",
  "phone_number": "12"
}

HTTP 400
[Asserts]
jsonpath "$.error.fields" count == 3
# Field order follows the validation order in updateMe: email, phone_number, name.
jsonpath "$.error.fields[0].field" == "email"
jsonpath "$.error.fields[1].field" == "phone_number"
jsonpath "$.error.fields[2].field" == "name"


PUT {{USERS_URL}}/me
Authorization: Bearer {{access_token}}
Content-Type: application/json
{
  "email": "other@example.com"
}

HTTP 409
[Asserts]
jsonpath "$.error.code" == "email_taken"


# --- soft delete --------------------------------------------------------------

DELETE {{USERS_URL}}/me
Authorization: Bearer {{access_token}}

HTTP 204


# Deleting twice is a missing account, not a silent success. This endpoint could
# not succeed at all while the query said "purge_at <> NULL".

DELETE {{USERS_URL}}/me
Authorization: Bearer {{access_token}}

HTTP 404
[Asserts]
jsonpath "$.error.code" == "account_not_found"


GET {{USERS_URL}}/me
Authorization: Bearer {{access_token}}

HTTP 404
[Asserts]
jsonpath "$.error.code" == "account_not_found"


# A deleted account cannot sign in any more.

POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "petr@example.com",
  "password": "correcthorse"
}

HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_credentials"
