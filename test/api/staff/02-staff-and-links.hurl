POST {{STAFF_URL}}/auth/login
{
  "login": "{{ADMIN_LOGIN}}",
  "password": "{{ADMIN_PASSWORD}}"
}
HTTP 200
[Captures]
admin_access: jsonpath "$.access_token"

POST {{STAFF_URL}}
Authorization: Bearer {{admin_access}}
{
  "first_name": "Ivan"
}
HTTP 200
[Captures]
link_id: jsonpath "$.link_id"
secret: jsonpath "$.secret"
[Asserts]
jsonpath "$.link_id" isString
jsonpath "$.secret" isString

GET {{STAFF_URL}}?status=pending
Authorization: Bearer {{admin_access}}
HTTP 200
[Captures]
mgr_id: jsonpath "$[0].id"
[Asserts]
jsonpath "$" count == 1
jsonpath "$[0].login" == null
jsonpath "$[0].status" == "pending"

GET {{STAFF_URL}}/{{mgr_id}}
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{mgr_id}}"

GET {{STAFF_URL}}/{{ADMIN_LOGIN}}
Authorization: Bearer {{admin_access}}
HTTP 404
[Asserts]
jsonpath "$.error.code" == "staff_not_found"

GET {{STAFF_URL}}/activation-links/{{mgr_id}}
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$" count == 1
jsonpath "$[0].id" == "{{link_id}}"
jsonpath "$[0].status" == "pending"

GET {{STAFF_URL}}/activation-links/{{mgr_id}}?id={{link_id}}
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{link_id}}"

POST {{STAFF_URL}}/activation-links/{{mgr_id}}
Authorization: Bearer {{admin_access}}
HTTP 409
[Asserts]
jsonpath "$.error.code" == "activation_link_exists"

DELETE {{STAFF_URL}}/activation-links/{{mgr_id}}/{{link_id}}
Authorization: Bearer {{admin_access}}
HTTP 204

DELETE {{STAFF_URL}}/activation-links/{{mgr_id}}/{{link_id}}
Authorization: Bearer {{admin_access}}
HTTP 404
[Asserts]
jsonpath "$.error.code" == "activation_link_not_found"

POST {{STAFF_URL}}/activation-links/{{mgr_id}}
Authorization: Bearer {{admin_access}}
HTTP 200
[Captures]
link_id_2: jsonpath "$.link_id"
secret_2: jsonpath "$.secret"
[Asserts]
jsonpath "$.link_id" != "{{link_id}}"
jsonpath "$.secret" isString

POST {{STAFF_URL}}/activation-links/activate/{{link_id_2}}
{
  "login": "manager1",
  "password": "managerpass1"
}
HTTP 400
[Asserts]
jsonpath "$.error.code" == "validation_failed"

POST {{STAFF_URL}}/activation-links/activate/{{link_id_2}}?secret=wrongsecretvalue1234
{
  "login": "manager1",
  "password": "managerpass1"
}
HTTP 409
[Asserts]
jsonpath "$.error.code" == "activation_link_unavailable"

POST {{STAFF_URL}}/activation-links/activate/{{link_id_2}}?secret={{secret_2}}
{
  "login": "manager1",
  "password": "managerpass1"
}
HTTP 200
[Captures]
mgr_access: jsonpath "$.access_token"
mgr_refresh: jsonpath "$.refresh_token"
[Asserts]
jsonpath "$.access_token" isString
jsonpath "$.refresh_token" isString

GET {{STAFF_URL}}/me
Authorization: Bearer {{mgr_access}}
HTTP 200
[Asserts]
jsonpath "$.login" == "manager1"
jsonpath "$.status" == "activated"

POST {{STAFF_URL}}/auth/refresh
{
  "refresh_token": "{{mgr_refresh}}"
}
HTTP 200
[Captures]
mgr_access: jsonpath "$.access_token"

GET {{STAFF_URL}}/manager1
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{mgr_id}}"
jsonpath "$.login" == "manager1"

POST {{STAFF_URL}}/activation-links/activate/{{link_id_2}}?secret={{secret_2}}
{
  "login": "manager1",
  "password": "managerpass1"
}
HTTP 409
[Asserts]
jsonpath "$.error.code" == "activation_link_unavailable"

POST {{STAFF_URL}}/activation-links/{{mgr_id}}
Authorization: Bearer {{admin_access}}
HTTP 409
[Asserts]
jsonpath "$.error.code" == "staff_not_pending"

GET {{STAFF_URL}}
Authorization: Bearer {{mgr_access}}
HTTP 403

GET {{STAFF_URL}}/activation-links/{{mgr_id}}
Authorization: Bearer {{mgr_access}}
HTTP 403

PUT {{STAFF_URL}}/me/password
Authorization: Bearer {{mgr_access}}
{
  "new_password": "managerpass2"
}
HTTP 204

POST {{STAFF_URL}}/auth/login
{
  "login": "manager1",
  "password": "managerpass1"
}
HTTP 401

POST {{STAFF_URL}}/auth/login
{
  "login": "manager1",
  "password": "managerpass2"
}
HTTP 200

POST {{STAFF_URL}}/{{mgr_id}}/block
Authorization: Bearer {{admin_access}}
HTTP 204

POST {{STAFF_URL}}/auth/login
{
  "login": "manager1",
  "password": "managerpass2"
}
HTTP 401

POST {{STAFF_URL}}/{{mgr_id}}/unblock
Authorization: Bearer {{admin_access}}
HTTP 204

POST {{STAFF_URL}}/auth/login
{
  "login": "manager1",
  "password": "managerpass2"
}
HTTP 200
