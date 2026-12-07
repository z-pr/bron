POST {{USERS_URL}}/auth/register
{
  "name": "Restore User",
  "email": "restore@example.com",
  "phone_number": "+79164443322",
  "password": "oldpass123"
}
HTTP 200
[Captures]
access: jsonpath "$.access_token"
refresh: jsonpath "$.refresh_token"

DELETE {{USERS_URL}}/me
Authorization: Bearer {{access}}
HTTP 204

POST {{USERS_URL}}/auth/login
{
  "unq": "restore@example.com",
  "password": "oldpass123"
}
HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_credentials"

POST {{USERS_URL}}/auth/restore
{
  "unq": "",
  "password": "123",
  "new_password": "123"
}
HTTP 400
[Asserts]
jsonpath "$.error.code" == "validation_failed"
jsonpath "$.error.fields" count == 3

POST {{USERS_URL}}/auth/restore
{
  "unq": "restore@example.com",
  "password": "wrongpass1",
  "new_password": "newpass456"
}
HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_credentials"

POST {{USERS_URL}}/auth/restore
{
  "unq": "restore@example.com",
  "password": "oldpass123",
  "new_password": "newpass456"
}
HTTP 204

POST {{USERS_URL}}/auth/refresh
{
  "refresh_token": "{{refresh}}"
}
HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_refresh_token"

POST {{USERS_URL}}/auth/login
{
  "unq": "restore@example.com",
  "password": "oldpass123"
}
HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_credentials"

POST {{USERS_URL}}/auth/login
{
  "unq": "restore@example.com",
  "password": "newpass456"
}
HTTP 200
[Captures]
new_access: jsonpath "$.access_token"

GET {{USERS_URL}}/me
Authorization: Bearer {{new_access}}
HTTP 200
[Asserts]
jsonpath "$.email" == "restore@example.com"

POST {{USERS_URL}}/auth/restore
{
  "unq": "restore@example.com",
  "password": "newpass456",
  "new_password": "anotherpass7"
}
HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_credentials"
