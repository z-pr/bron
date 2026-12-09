POST {{STAFF_URL}}/auth/login
{
  "login": "{{ADMIN_LOGIN}}",
  "password": "wrongpassword1"
}
HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_credentials"

POST {{STAFF_URL}}/auth/login
{
  "login": "unknownstaff",
  "password": "wrongpassword1"
}
HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_credentials"

POST {{STAFF_URL}}/auth/login
{
  "login": "ab",
  "password": "123"
}
HTTP 400
[Asserts]
jsonpath "$.error.code" == "validation_failed"
jsonpath "$.error.fields" count == 2

POST {{STAFF_URL}}/auth/login
{
  "login": "{{ADMIN_LOGIN}}",
  "password": "{{ADMIN_PASSWORD}}"
}
HTTP 200
[Captures]
admin_access: jsonpath "$.access_token"
admin_refresh: jsonpath "$.refresh_token"
[Asserts]
jsonpath "$.access_token" isString
jsonpath "$.refresh_token" isString

GET {{STAFF_URL}}/me
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$.login" == "{{ADMIN_LOGIN}}"
jsonpath "$.status" == "activated"

POST {{STAFF_URL}}/auth/refresh
{
  "refresh_token": "{{admin_refresh}}"
}
HTTP 200
[Captures]
admin_access_2: jsonpath "$.access_token"
admin_refresh_2: jsonpath "$.refresh_token"

POST {{STAFF_URL}}/auth/refresh
{
  "refresh_token": "{{admin_refresh}}"
}
HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_refresh_token"

GET {{STAFF_URL}}/auth/logout
Authorization: Bearer {{admin_access_2}}
Refresh-Token: {{admin_refresh_2}}
HTTP 204

GET {{STAFF_URL}}/me
Authorization: Bearer {{admin_access_2}}
HTTP 401

POST {{STAFF_URL}}/auth/refresh
{
  "refresh_token": "{{admin_refresh_2}}"
}
HTTP 401
[Asserts]
jsonpath "$.error.code" == "invalid_refresh_token"
