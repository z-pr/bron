POST {{USERS_URL}}/auth/register
{
  "name": "Account User",
  "email": "accounttest@example.com",
  "phone_number": "+79161112233",
  "password": "accountpass1"
}
HTTP 200
[Captures]
access: jsonpath "$.access_token"

GET {{USERS_URL}}/me/account
Authorization: Bearer {{access}}
HTTP 200
[Asserts]
jsonpath "$.id" isString
jsonpath "$.balance" == 0

GET {{USERS_URL}}/me/top-ups
Authorization: Bearer {{access}}
HTTP 200
[Asserts]
jsonpath "$" count == 0

GET {{USERS_URL}}/me/top-ups/not-a-uuid
Authorization: Bearer {{access}}
HTTP 400
[Asserts]
jsonpath "$.error.code" == "validation_failed"

GET {{USERS_URL}}/me/top-ups/01a23d75-d9bf-71b2-b933-1b35c5a9b642
Authorization: Bearer {{access}}
HTTP 404
[Asserts]
jsonpath "$.error.code" == "top_up_not_found"
