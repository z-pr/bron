POST {{STAFF_URL}}/auth/login
{
  "login": "{{ADMIN_LOGIN}}",
  "password": "{{ADMIN_PASSWORD}}"
}
HTTP 200
[Captures]
admin_access: jsonpath "$.access_token"

POST {{USERS_URL}}/auth/register
{
  "name": "Client One",
  "email": "staffread@example.com",
  "phone_number": "+79165554433",
  "password": "clientpass1"
}
HTTP 200
[Captures]
user_access: jsonpath "$.access_token"

GET {{USERS_URL}}/me
Authorization: Bearer {{user_access}}
HTTP 200
[Captures]
user_id: jsonpath "$.id"

GET {{USERS_URL}}/me/sessions
Authorization: Bearer {{user_access}}
HTTP 200
[Captures]
session_id: jsonpath "$[0].id"

GET {{STAFF_URL}}/users
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$" count >= 1

GET {{STAFF_URL}}/users/{{user_id}}
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{user_id}}"
jsonpath "$.email" == "staffread@example.com"

GET {{STAFF_URL}}/users/not-a-uuid
Authorization: Bearer {{admin_access}}
HTTP 400
[Asserts]
jsonpath "$.error.code" == "validation_failed"

GET {{STAFF_URL}}/users/01a23d75-d9bf-71b2-b933-1b35c5a9b642
Authorization: Bearer {{admin_access}}
HTTP 404
[Asserts]
jsonpath "$.error.code" == "account_not_found"

GET {{STAFF_URL}}/accounts
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$" count >= 1

GET {{STAFF_URL}}/users/{{user_id}}/account
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$.balance" == 0

GET {{STAFF_URL}}/users/{{user_id}}/top-ups
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$" count == 0

GET {{STAFF_URL}}/users/{{user_id}}/sessions
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$" count >= 1

GET {{STAFF_URL}}/users/{{user_id}}/sessions?id={{session_id}}
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{session_id}}"
