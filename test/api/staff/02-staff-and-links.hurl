POST {{STAFF_URL}}/auth/login
{
  "login": "{{ADMIN_LOGIN}}",
  "password": "{{ADMIN_PASSWORD}}"
}
HTTP 200
[Captures]
admin_access: jsonpath "$.access_token"

POST {{STAFF_URL}}/staff
Authorization: Bearer {{admin_access}}
{
  "login": "manager1",
  "first_name": "Ivan"
}
HTTP 200
[Captures]
link_id: jsonpath "$.link_id"
[Asserts]
jsonpath "$.link_id" isString

POST {{STAFF_URL}}/staff
Authorization: Bearer {{admin_access}}
{
  "login": "manager1",
  "first_name": "Ivan"
}
HTTP 409
[Asserts]
jsonpath "$.error.code" == "login_taken"

GET {{STAFF_URL}}/staff?login=manager1
Authorization: Bearer {{admin_access}}
HTTP 200
[Captures]
mgr_id: jsonpath "$.id"
[Asserts]
jsonpath "$.login" == "manager1"
jsonpath "$.status" == "pending"

GET {{STAFF_URL}}/staff/{{mgr_id}}
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{mgr_id}}"

GET {{STAFF_URL}}/staff?status=pending
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$" count >= 1

GET {{STAFF_URL}}/staff/{{mgr_id}}/activation-links
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$" count == 1
jsonpath "$[0].id" == "{{link_id}}"
jsonpath "$[0].status" == "pending"

GET {{STAFF_URL}}/staff/{{mgr_id}}/activation-links?id={{link_id}}
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{link_id}}"

POST {{STAFF_URL}}/staff/{{mgr_id}}/activation-links
Authorization: Bearer {{admin_access}}
HTTP 409
[Asserts]
jsonpath "$.error.code" == "activation_link_exists"

DELETE {{STAFF_URL}}/staff/{{mgr_id}}/activation-links/{{link_id}}
Authorization: Bearer {{admin_access}}
HTTP 204

DELETE {{STAFF_URL}}/staff/{{mgr_id}}/activation-links/{{link_id}}
Authorization: Bearer {{admin_access}}
HTTP 404
[Asserts]
jsonpath "$.error.code" == "activation_link_not_found"

POST {{STAFF_URL}}/staff/{{mgr_id}}/activation-links
Authorization: Bearer {{admin_access}}
HTTP 200
[Captures]
link_id_2: jsonpath "$.link_id"
[Asserts]
jsonpath "$.link_id" != "{{link_id}}"

POST {{STAFF_URL}}/activation-links/activate
{
  "login": "manager1",
  "password": "managerpass1"
}
HTTP 204

POST {{STAFF_URL}}/activation-links/activate
{
  "login": "manager1",
  "password": "managerpass1"
}
HTTP 409
[Asserts]
jsonpath "$.error.code" == "staff_not_pending"

POST {{STAFF_URL}}/auth/login
{
  "login": "manager1",
  "password": "managerpass1"
}
HTTP 200
[Captures]
mgr_access: jsonpath "$.access_token"

GET {{STAFF_URL}}/staff
Authorization: Bearer {{mgr_access}}
HTTP 403

GET {{STAFF_URL}}/staff/{{mgr_id}}/activation-links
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

POST {{STAFF_URL}}/staff/{{mgr_id}}/block
Authorization: Bearer {{admin_access}}
HTTP 204

POST {{STAFF_URL}}/auth/login
{
  "login": "manager1",
  "password": "managerpass2"
}
HTTP 401

POST {{STAFF_URL}}/staff/{{mgr_id}}/unblock
Authorization: Bearer {{admin_access}}
HTTP 204

POST {{STAFF_URL}}/auth/login
{
  "login": "manager1",
  "password": "managerpass2"
}
HTTP 200
