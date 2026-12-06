# Registration: normalisation at the edge, uniqueness, and per-field errors.

# --- happy path: messy input is normalised before it is stored ---------------

POST {{USERS_URL}}/auth/register
Content-Type: application/json
{
  "name": "  Anna   Petrowna ",
  "email": "  ANNA@Example.COM ",
  "phone_number": "+7 (916) 123-45-67",
  "password": "abcdefgh"
}

HTTP 200
[Captures]
access_token: jsonpath "$.access_token"
refresh_token: jsonpath "$.refresh_token"
[Asserts]
header "Content-Type" contains "application/json"
# Success payloads stay bare: no {"data": ...} wrapper.
jsonpath "$.data" not exists
jsonpath "$.access_token" exists
jsonpath "$.refresh_token" exists
# On success the correlation id travels in the header; only the error envelope
# repeats it in the body.
header "X-Request-Id" exists


# The stored profile must hold the normalised values, not what was sent.

GET {{USERS_URL}}/me
Authorization: Bearer {{access_token}}

HTTP 200
[Asserts]
jsonpath "$.email" == "anna@example.com"
jsonpath "$.phone_number" == "9161234567"
jsonpath "$.name" == "Anna Petrowna"
jsonpath "$.updated_at" exists


# --- uniqueness ---------------------------------------------------------------

POST {{USERS_URL}}/auth/register
Content-Type: application/json
{
  "name": "Bob",
  "email": "anna@example.com",
  "phone_number": "9160001111",
  "password": "abcdefgh"
}

HTTP 409
[Asserts]
jsonpath "$.error.code" == "email_taken"
jsonpath "$.error.fields[0].field" == "email"
# The driver's words must never reach the client.
body not contains "SQLSTATE"
body not contains "uq_users_email"
body not contains "duplicate key"


# The phone registered as "+7 (916) 123-45-67" must collide in its bare form,
# which is what proves the normalisation reached storage.

POST {{USERS_URL}}/auth/register
Content-Type: application/json
{
  "name": "Bob",
  "email": "bob@example.com",
  "phone_number": "9161234567",
  "password": "abcdefgh"
}

HTTP 409
[Asserts]
jsonpath "$.error.code" == "phone_taken"
jsonpath "$.error.fields[0].field" == "phone_number"


# --- validation ---------------------------------------------------------------

# Every bad field comes back in one response, not just the first.

POST {{USERS_URL}}/auth/register
Content-Type: application/json
{
  "name": "A",
  "email": "not-an-email",
  "phone_number": "123",
  "password": "x"
}

HTTP 400
[Asserts]
jsonpath "$.error.code" == "validation_failed"
jsonpath "$.error.fields" count == 4
# Field order follows the validation order in the register handler:
# name, email, phone_number, password.
jsonpath "$.error.fields[0].field" == "name"
jsonpath "$.error.fields[1].field" == "email"
jsonpath "$.error.fields[2].field" == "phone_number"
jsonpath "$.error.fields[3].field" == "password"
jsonpath "$.error.request_id" exists


# A display-name address is not an identity.

POST {{USERS_URL}}/auth/register
Content-Type: application/json
{
  "name": "Ivan",
  "email": "Иван <ivan@example.com>",
  "phone_number": "9160002222",
  "password": "abcdefgh"
}

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].field" == "email"
jsonpath "$.error.fields[0].code" == "invalid_format"


# An unknown member is rejected rather than silently dropped, so a typo like
# "emial" cannot create an account with no address.

POST {{USERS_URL}}/auth/register
Content-Type: application/json
{
  "name": "Typo",
  "emial": "typo@example.com",
  "phone_number": "9160003333",
  "password": "abcdefgh"
}

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].field" == "emial"
jsonpath "$.error.fields[0].code" == "invalid_field"


# Malformed JSON.

POST {{USERS_URL}}/auth/register
Content-Type: application/json
`{"name":`

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].code" == "malformed_json"


# No body at all.

POST {{USERS_URL}}/auth/register
Content-Type: application/json

HTTP 400
[Asserts]
jsonpath "$.error.code" == "validation_failed"


# Every failure above carries a request id, so a user can quote it in a report
# and it can be found in the server log.

POST {{USERS_URL}}/auth/register
Content-Type: application/json
{
  "name": "Req",
  "email": "bad-address",
  "phone_number": "9160004444",
  "password": "abcdefgh"
}

HTTP 400
[Asserts]
header "Content-Type" contains "application/json"
header "X-Request-Id" exists
jsonpath "$.error.request_id" exists
