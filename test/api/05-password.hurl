# Password change and the session revocation that must come with it.

POST {{USERS_URL}}/auth/register
Content-Type: application/json
{
  "name": "Password Test",
  "email": "password@example.com",
  "phone_number": "9163330001",
  "password": "correcthorse"
}

HTTP 200
[Captures]
access_token: jsonpath "$.access_token"


# A second session, so the revocation has more than one row to prove itself on.

POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "password@example.com",
  "password": "correcthorse"
}

HTTP 200
[Captures]
second_refresh: jsonpath "$.refresh_token"


# --- validation ---------------------------------------------------------------
# Was HTTP 500 with "some err: password should be 8-30 chars".

PUT {{USERS_URL}}/me/password
Authorization: Bearer {{access_token}}
Content-Type: application/json
{
  "new_password": "short"
}

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].field" == "new_password"
jsonpath "$.error.fields[0].code" == "too_short"


PUT {{USERS_URL}}/me/password
Authorization: Bearer {{access_token}}
Content-Type: application/json
{
  "new_password": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
}

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].code" == "too_long"


PUT {{USERS_URL}}/me/password
Authorization: Bearer {{access_token}}
Content-Type: application/json
{}

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].code" == "required"


PUT {{USERS_URL}}/me/password
Content-Type: application/json
{
  "new_password": "correcthorse"
}

HTTP 401


# --- change -------------------------------------------------------------------

PUT {{USERS_URL}}/me/password
Authorization: Bearer {{access_token}}
Content-Type: application/json
{
  "new_password": "brandnewpass1"
}

HTTP 204


# --- consequences -------------------------------------------------------------

# The old password no longer works.

POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "password@example.com",
  "password": "correcthorse"
}

HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_credentials"


# The new one does.

POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "password@example.com",
  "password": "brandnewpass1"
}

HTTP 200


# Both refresh tokens are dead: a stolen one must not outlive the password that
# was changed to stop it.

POST {{USERS_URL}}/auth/refresh
Content-Type: application/json
{
  "refresh_token": "{{second_refresh}}"
}

HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_refresh_token"
jsonpath "$.error.message" == "Сеанс истёк или уже завершён. Войдите заново."


# The access token is a stateless JWT with no session reference, so it survives
# until its own expiry. This assertion documents that known limitation: it is
# why a jti claim is on the list of open items.

GET {{USERS_URL}}/me
Authorization: Bearer {{access_token}}

HTTP 200
