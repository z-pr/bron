# Sign-in: identifier normalisation and the enumeration guard.

POST {{USERS_URL}}/auth/register
Content-Type: application/json
{
  "name": "Login Test",
  "email": "login@example.com",
  "phone_number": "+7 (916) 555-00-11",
  "password": "correcthorse"
}

HTTP 200


# --- every spelling of the same identifier must work --------------------------

POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "login@example.com",
  "password": "correcthorse"
}

HTTP 200
[Asserts]
jsonpath "$.access_token" exists
jsonpath "$.refresh_token" exists


POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "LOGIN@Example.COM",
  "password": "correcthorse"
}

HTTP 200


POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "9165550011",
  "password": "correcthorse"
}

HTTP 200


POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "+79165550011",
  "password": "correcthorse"
}

HTTP 200


POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "8 (916) 555-00-11",
  "password": "correcthorse"
}

HTTP 200


# --- the enumeration guard ----------------------------------------------------
# An unknown account and a wrong password must be indistinguishable: same
# status, same code, same message. The previous build answered "user not found:
# no rows in result set" for one and "invalid credentials" for the other.

POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "login@example.com",
  "password": "wrongpassword"
}

HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_credentials"
jsonpath "$.error.message" == "Неверная почта, телефон или пароль."
body not contains "no rows"


POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "nobody@nowhere.invalid",
  "password": "wrongpassword"
}

HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_credentials"
jsonpath "$.error.message" == "Неверная почта, телефон или пароль."
body not contains "not found"


POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "9160009999",
  "password": "wrongpassword"
}

HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_credentials"
jsonpath "$.error.message" == "Неверная почта, телефон или пароль."


# --- request validation -------------------------------------------------------

POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "",
  "password": "correcthorse"
}

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].field" == "unq"
jsonpath "$.error.fields[0].code" == "required"


POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "login@example.com",
  "password": "short"
}

HTTP 400
[Asserts]
jsonpath "$.error.fields[0].field" == "password"
jsonpath "$.error.fields[0].code" == "too_short"


# A malformed identifier is a request problem, not a credential problem: it must
# stay 400 and not be masked into the 401 above.

POST {{USERS_URL}}/auth/login
Content-Type: application/json
{
  "unq": "123",
  "password": "correcthorse"
}

HTTP 400
[Asserts]
jsonpath "$.error.code" == "validation_failed"
