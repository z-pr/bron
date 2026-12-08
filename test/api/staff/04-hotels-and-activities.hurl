POST {{STAFF_URL}}/auth/login
{
  "login": "{{ADMIN_LOGIN}}",
  "password": "{{ADMIN_PASSWORD}}"
}
HTTP 200
[Captures]
admin_access: jsonpath "$.access_token"

GET {{STAFF_URL}}/me
Authorization: Bearer {{admin_access}}
HTTP 200
[Captures]
admin_id: jsonpath "$.id"

POST {{STAFF_URL}}/auth/login
{
  "login": "manager1",
  "password": "managerpass2"
}
HTTP 200
[Captures]
mgr_access: jsonpath "$.access_token"

POST {{USERS_URL}}/auth/login
{
  "unq": "staffread@example.com",
  "password": "clientpass1"
}
HTTP 200
[Captures]
user_access: jsonpath "$.access_token"

POST {{HOTELS_URL}}
Authorization: Bearer {{user_access}}
{
  "name": "Forbidden Hotel",
  "country": "Russia",
  "city": "Moscow",
  "address": "Arbat 1"
}
HTTP 403

POST {{HOTELS_URL}}
Authorization: Bearer {{admin_access}}
{
  "name": "Grand Plaza",
  "country": "Russia",
  "city": "Moscow",
  "address": "Tverskaya 1"
}
HTTP 200
[Captures]
hotel_id: jsonpath "$.id"
[Asserts]
jsonpath "$.id" isString

PUT {{HOTELS_URL}}/{{hotel_id}}
Authorization: Bearer {{admin_access}}
{
  "name": "Grand Plaza Updated"
}
HTTP 204

PATCH {{HOTELS_URL}}/{{hotel_id}}/status
Authorization: Bearer {{admin_access}}
{
  "status": "unavailable"
}
HTTP 204

PATCH {{HOTELS_URL}}/{{hotel_id}}/status
Authorization: Bearer {{admin_access}}
{
  "status": "active"
}
HTTP 204

POST {{HOTELS_URL}}/{{hotel_id}}/contacts
Authorization: Bearer {{admin_access}}
{
  "kind": "phone",
  "value": "+79161234567"
}
HTTP 200
[Captures]
contact_id: jsonpath "$.id"

POST {{HOTELS_URL}}/{{hotel_id}}/contacts
Authorization: Bearer {{admin_access}}
{
  "kind": "phone",
  "value": "+79161234567"
}
HTTP 409
[Asserts]
jsonpath "$.error.code" == "contact_exists"

POST {{HOTELS_URL}}/{{hotel_id}}/room-classes
Authorization: Bearer {{admin_access}}
{
  "name": "Standard"
}
HTTP 200
[Captures]
class_id: jsonpath "$.id"

POST {{HOTELS_URL}}/{{hotel_id}}/room-classes
Authorization: Bearer {{admin_access}}
{
  "name": "Standard"
}
HTTP 409
[Asserts]
jsonpath "$.error.code" == "room_class_exists"

POST {{HOTELS_URL}}/{{hotel_id}}/room-classes
Authorization: Bearer {{admin_access}}
{
  "name": "TempClass"
}
HTTP 200
[Captures]
temp_class_id: jsonpath "$.id"

DELETE {{HOTELS_URL}}/{{hotel_id}}/room-classes/{{temp_class_id}}
Authorization: Bearer {{admin_access}}
HTTP 204

POST {{HOTELS_URL}}/{{hotel_id}}/rooms
Authorization: Bearer {{admin_access}}
{
  "class_id": "{{class_id}}",
  "name": "101",
  "max_persons": 2,
  "night_price": 1000
}
HTTP 200
[Captures]
room_id: jsonpath "$.id"

PUT {{HOTELS_URL}}/{{hotel_id}}/rooms/{{room_id}}
Authorization: Bearer {{admin_access}}
{
  "night_price": 1200
}
HTTP 204

PUT {{HOTELS_URL}}/{{hotel_id}}/rooms/{{room_id}}
Authorization: Bearer {{admin_access}}
{
  "night_price": 1000
}
HTTP 204

PATCH {{HOTELS_URL}}/{{hotel_id}}/rooms/{{room_id}}/status
Authorization: Bearer {{admin_access}}
{
  "status": "unavailable"
}
HTTP 204

PATCH {{HOTELS_URL}}/{{hotel_id}}/rooms/{{room_id}}/status
Authorization: Bearer {{admin_access}}
{
  "status": "active"
}
HTTP 204

GET {{HOTELS_URL}}/{{hotel_id}}
HTTP 200
[Asserts]
jsonpath "$.name" == "Grand Plaza Updated"
jsonpath "$.created_by" not exists

GET {{HOTELS_URL}}/{{hotel_id}}/contacts
HTTP 200
[Asserts]
jsonpath "$" count == 1
jsonpath "$[0].created_by" not exists

GET {{HOTELS_URL}}/{{hotel_id}}/room-classes
HTTP 200
[Asserts]
jsonpath "$" count == 1
jsonpath "$[0].created_by" not exists

GET {{HOTELS_URL}}/{{hotel_id}}/rooms/{{room_id}}
HTTP 200
[Asserts]
jsonpath "$.name" == "101"
jsonpath "$.created_by" not exists

GET {{HOTELS_URL}}/{{hotel_id}}
Authorization: Bearer {{user_access}}
HTTP 200
[Asserts]
jsonpath "$.created_by" not exists

GET {{HOTELS_URL}}/{{hotel_id}}/rooms/{{room_id}}
Authorization: Bearer {{user_access}}
HTTP 200
[Asserts]
jsonpath "$.created_by" not exists

GET {{HOTELS_URL}}/{{hotel_id}}
Authorization: Bearer {{mgr_access}}
HTTP 200
[Asserts]
jsonpath "$.created_by" == "{{admin_id}}"

GET {{HOTELS_URL}}/{{hotel_id}}/contacts
Authorization: Bearer {{mgr_access}}
HTTP 200
[Asserts]
jsonpath "$[0].created_by" == "{{admin_id}}"

GET {{HOTELS_URL}}/{{hotel_id}}/room-classes
Authorization: Bearer {{mgr_access}}
HTTP 200
[Asserts]
jsonpath "$[0].created_by" == "{{admin_id}}"

GET {{HOTELS_URL}}/{{hotel_id}}/rooms/{{room_id}}
Authorization: Bearer {{mgr_access}}
HTTP 200
[Asserts]
jsonpath "$.created_by" == "{{admin_id}}"

DELETE {{HOTELS_URL}}/{{hotel_id}}/contacts/{{contact_id}}
Authorization: Bearer {{admin_access}}
HTTP 204

GET {{STAFF_URL}}/activities
Authorization: Bearer {{user_access}}
HTTP 403

GET {{STAFF_URL}}/activities
Authorization: Bearer {{mgr_access}}
HTTP 403

GET {{STAFF_URL}}/activities?entity_type=hotel&entity_id={{hotel_id}}
Authorization: Bearer {{admin_access}}
HTTP 200
[Captures]
activity_id: jsonpath "$[0].id"
[Asserts]
jsonpath "$" count >= 4

GET {{STAFF_URL}}/activities/{{activity_id}}
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{activity_id}}"
jsonpath "$.staff_id" == "{{admin_id}}"
jsonpath "$.details" isCollection

GET {{STAFF_URL}}/activities?action=delete&entity_type=hotel_contact
Authorization: Bearer {{admin_access}}
HTTP 200
[Asserts]
jsonpath "$" count >= 1
