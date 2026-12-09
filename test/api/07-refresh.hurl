# Refresh token rotation, and logout.

POST {{USERS_URL}}/auth/register
Content-Type: application/json
{
  "name": "Refresh Test",
  "email": "refresh@example.com",
  "phone_number": "9161110001",
  "password": "correcthorse"
}

HTTP 200
[Captures]
access_token: jsonpath "$.access_token"
first_refresh: jsonpath "$.refresh_token"


# --- validation ---------------------------------------------------------------

POST {{USERS_URL}}/auth/refresh
Content-Type: application/json
{
  "refresh_token": ""
}

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].field" == "refresh_token"
jsonpath "$.error.fields[0].code" == "required"


POST {{USERS_URL}}/auth/refresh
Content-Type: application/json
{
  "refresh_token": "not-a-real-token"
}

HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_refresh_token"
jsonpath "$.error.message" == "Сеанс истёк или уже завершён. Войдите заново"


# Unknown members are rejected here too.

POST {{USERS_URL}}/auth/refresh
Content-Type: application/json
{
  "refresh_token": "{{first_refresh}}",
  "extra": true
}

HTTP 400


# --- rotation -----------------------------------------------------------------
# No Authorization header: an expired access token is the usual reason to be
# here, so requiring one would make the endpoint unusable.

POST {{USERS_URL}}/auth/refresh
Content-Type: application/json
{
  "refresh_token": "{{first_refresh}}"
}

HTTP 200
[Captures]
second_refresh: jsonpath "$.refresh_token"
second_access: jsonpath "$.access_token"
[Asserts]
jsonpath "$.access_token" exists
jsonpath "$.refresh_token" != "{{first_refresh}}"


# Replaying the rotated-out token must fail, otherwise stealing one is enough.

POST {{USERS_URL}}/auth/refresh
Content-Type: application/json
{
  "refresh_token": "{{first_refresh}}"
}

HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_refresh_token"


# The new one works.

POST {{USERS_URL}}/auth/refresh
Content-Type: application/json
{
  "refresh_token": "{{second_refresh}}"
}

HTTP 200
[Captures]
third_refresh: jsonpath "$.refresh_token"


# The access token issued by a refresh is usable.

GET {{USERS_URL}}/me
Authorization: Bearer {{second_access}}

HTTP 200
[Asserts]
jsonpath "$.email" == "refresh@example.com"


# --- logout -------------------------------------------------------------------

GET {{USERS_URL}}/auth/logout
Authorization: Bearer {{second_access}}

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].field" == "Refresh-Token"


GET {{USERS_URL}}/auth/logout
Refresh-Token: {{third_refresh}}

HTTP 401


GET {{USERS_URL}}/auth/logout
Authorization: Bearer {{second_access}}
Refresh-Token: {{third_refresh}}

HTTP 204


# A revoked token cannot be used to refresh or to log out again.

POST {{USERS_URL}}/auth/refresh
Content-Type: application/json
{
  "refresh_token": "{{third_refresh}}"
}

HTTP 401


GET {{USERS_URL}}/me
Authorization: Bearer {{second_access}}

HTTP 401


GET {{USERS_URL}}/auth/logout
Authorization: Bearer {{second_access}}
Refresh-Token: {{third_refresh}}

HTTP 401
