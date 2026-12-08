POST {{STAFF_URL}}/auth/login
{
  "login": "{{ADMIN_LOGIN}}",
  "password": "{{ADMIN_PASSWORD}}"
}
HTTP 200
[Captures]
admin_access: jsonpath "$.access_token"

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

POST {{USERS_URL}}/auth/register
{
  "name": "Other Booking User",
  "email": "bookingother@example.com",
  "phone_number": "+79169998877",
  "password": "otherpass1"
}
HTTP 200
[Captures]
other_access: jsonpath "$.access_token"

GET {{USERS_URL}}/me/account
Authorization: Bearer {{user_access}}
HTTP 200
[Asserts]
jsonpath "$.balance" == 10000

GET {{USERS_URL}}/me/top-ups
Authorization: Bearer {{user_access}}
HTTP 200
[Captures]
topup_id: jsonpath "$[0].id"
[Asserts]
jsonpath "$" count == 1

GET {{USERS_URL}}/me/top-ups/{{topup_id}}
Authorization: Bearer {{user_access}}
HTTP 200
[Asserts]
jsonpath "$.amount" == 10000

GET {{USERS_URL}}/me/top-ups/{{topup_id}}
Authorization: Bearer {{other_access}}
HTTP 404
[Asserts]
jsonpath "$.error.code" == "top_up_not_found"

POST {{HOTELS_URL}}
Authorization: Bearer {{admin_access}}
{
  "name": "Booking Test Hotel",
  "country": "Russia",
  "city": "Sochi",
  "address": "Kurortny 5"
}
HTTP 200
[Captures]
hotel_id: jsonpath "$.id"

POST {{HOTELS_URL}}/{{hotel_id}}/room-classes
Authorization: Bearer {{admin_access}}
{
  "name": "Deluxe"
}
HTTP 200
[Captures]
class_id: jsonpath "$.id"

POST {{HOTELS_URL}}/{{hotel_id}}/rooms
Authorization: Bearer {{admin_access}}
{
  "class_id": "{{class_id}}",
  "name": "201",
  "max_persons": 2,
  "night_price": 1000
}
HTTP 200
[Captures]
room_id: jsonpath "$.id"

GET {{BOOKINGS_URL}}/me
Authorization: Bearer {{admin_access}}
HTTP 403

POST {{BOOKINGS_URL}}/hotels
Authorization: Bearer {{admin_access}}
{
  "room_id": "{{room_id}}",
  "check_in": "{{CHECKIN_FUTURE}}",
  "check_out": "{{CHECKOUT_FUTURE}}",
  "guests": 1
}
HTTP 403

GET {{BOOKINGS_URL}}
Authorization: Bearer {{user_access}}
HTTP 403

POST {{BOOKINGS_URL}}/hotels
Authorization: Bearer {{user_access}}
{
  "room_id": "{{room_id}}",
  "check_in": "{{CHECKIN_PAST}}",
  "check_out": "{{CHECKOUT_FUTURE}}",
  "guests": 1
}
HTTP 400
[Asserts]
jsonpath "$.error.code" == "validation_failed"

POST {{BOOKINGS_URL}}/hotels
Authorization: Bearer {{user_access}}
{
  "room_id": "{{room_id}}",
  "check_in": "{{CHECKIN_FUTURE}}",
  "check_out": "{{CHECKOUT_FUTURE}}",
  "guests": 3
}
HTTP 400
[Asserts]
jsonpath "$.error.code" == "guests_exceed_capacity"

POST {{BOOKINGS_URL}}/hotels
Authorization: Bearer {{other_access}}
{
  "room_id": "{{room_id}}",
  "check_in": "{{CHECKIN_FUTURE}}",
  "check_out": "{{CHECKOUT_FUTURE}}",
  "guests": 1
}
HTTP 409
[Asserts]
jsonpath "$.error.code" == "insufficient_funds"

POST {{BOOKINGS_URL}}/hotels
Authorization: Bearer {{user_access}}
{
  "room_id": "{{room_id}}",
  "check_in": "{{CHECKIN_FUTURE}}",
  "check_out": "{{CHECKOUT_FUTURE}}",
  "guests": 2
}
HTTP 200
[Captures]
booking_id: jsonpath "$.id"

GET {{BOOKINGS_URL}}/me/hotels/{{booking_id}}
Authorization: Bearer {{user_access}}
HTTP 200
[Asserts]
jsonpath "$.status" == "confirmed"
jsonpath "$.service_fee" == 100
jsonpath "$.total_price" == 2100
jsonpath "$.night_price" == 1000
jsonpath "$.hotel_id" == "{{hotel_id}}"

GET {{USERS_URL}}/me/account
Authorization: Bearer {{user_access}}
HTTP 200
[Asserts]
jsonpath "$.balance" == 7900

POST {{BOOKINGS_URL}}/hotels
Authorization: Bearer {{user_access}}
{
  "room_id": "{{room_id}}",
  "check_in": "{{CHECKIN_OVERLAP}}",
  "check_out": "{{CHECKOUT_OVERLAP}}",
  "guests": 1
}
HTTP 409
[Asserts]
jsonpath "$.error.code" == "room_already_booked"

GET {{USERS_URL}}/me/account
Authorization: Bearer {{user_access}}
HTTP 200
[Asserts]
jsonpath "$.balance" == 7900

POST {{BOOKINGS_URL}}/hotels
Authorization: Bearer {{user_access}}
{
  "room_id": "{{room_id}}",
  "check_in": "{{CHECKOUT_FUTURE}}",
  "check_out": "{{CHECKOUT_BACKTOBACK}}",
  "guests": 1
}
HTTP 200

GET {{USERS_URL}}/me/account
Authorization: Bearer {{user_access}}
HTTP 200
[Asserts]
jsonpath "$.balance" == 5800

GET {{BOOKINGS_URL}}/me/hotels/{{booking_id}}
Authorization: Bearer {{other_access}}
HTTP 404
[Asserts]
jsonpath "$.error.code" == "booking_not_found"

POST {{BOOKINGS_URL}}/me/hotels/{{booking_id}}/cancel
Authorization: Bearer {{other_access}}
HTTP 404
[Asserts]
jsonpath "$.error.code" == "booking_not_found"

POST {{BOOKINGS_URL}}/me/hotels/{{booking_id}}/cancel
Authorization: Bearer {{user_access}}
HTTP 204

GET {{USERS_URL}}/me/refunds
Authorization: Bearer {{user_access}}
HTTP 200
[Captures]
refund_id: jsonpath "$[0].id"
account_id: jsonpath "$[0].account_id"
[Asserts]
jsonpath "$" count == 1
jsonpath "$[0].amount" == 2000
jsonpath "$[0].booking_id" == "{{booking_id}}"

GET {{USERS_URL}}/me/refunds/{{refund_id}}
Authorization: Bearer {{user_access}}
HTTP 200
[Asserts]
jsonpath "$.amount" == 2000

GET {{USERS_URL}}/me/refunds/{{refund_id}}
Authorization: Bearer {{other_access}}
HTTP 404
[Asserts]
jsonpath "$.error.code" == "refund_not_found"

GET {{STAFF_URL}}/refunds
Authorization: Bearer {{user_access}}
HTTP 403

GET {{STAFF_URL}}/refunds
Authorization: Bearer {{mgr_access}}
HTTP 200
[Asserts]
jsonpath "$" count >= 1

GET {{STAFF_URL}}/refunds?booking_id={{booking_id}}
Authorization: Bearer {{mgr_access}}
HTTP 200
[Asserts]
jsonpath "$.id" == "{{refund_id}}"

GET {{STAFF_URL}}/refunds?account_id={{account_id}}
Authorization: Bearer {{mgr_access}}
HTTP 200
[Asserts]
jsonpath "$" count == 1

GET {{STAFF_URL}}/refunds/{{refund_id}}
Authorization: Bearer {{mgr_access}}
HTTP 200
[Asserts]
jsonpath "$.amount" == 2000

GET {{USERS_URL}}/me/account
Authorization: Bearer {{user_access}}
HTTP 200
[Asserts]
jsonpath "$.balance" == 7800

POST {{BOOKINGS_URL}}/me/hotels/{{booking_id}}/cancel
Authorization: Bearer {{user_access}}
HTTP 409
[Asserts]
jsonpath "$.error.code" == "booking_cannot_cancel"

POST {{BOOKINGS_URL}}/hotels
Authorization: Bearer {{user_access}}
{
  "room_id": "{{room_id}}",
  "check_in": "{{CHECKIN_FUTURE}}",
  "check_out": "{{CHECKOUT_FUTURE}}",
  "guests": 1
}
HTTP 200

POST {{BOOKINGS_URL}}/hotels
Authorization: Bearer {{user_access}}
{
  "room_id": "{{room_id}}",
  "check_in": "{{CHECKIN_TODAY}}",
  "check_out": "{{CHECKOUT_TODAY_PLUS2}}",
  "guests": 1
}
HTTP 200
[Captures]
today_booking_id: jsonpath "$.id"

POST {{BOOKINGS_URL}}/me/hotels/{{today_booking_id}}/cancel
Authorization: Bearer {{user_access}}
HTTP 409
[Asserts]
jsonpath "$.error.code" == "booking_cannot_cancel"

GET {{BOOKINGS_URL}}/me
Authorization: Bearer {{user_access}}
HTTP 200
[Asserts]
jsonpath "$" count >= 4

GET {{BOOKINGS_URL}}
Authorization: Bearer {{mgr_access}}
HTTP 200
[Asserts]
jsonpath "$" count >= 4

GET {{BOOKINGS_URL}}/hotels?hotel_id={{hotel_id}}
Authorization: Bearer {{mgr_access}}
HTTP 200
[Asserts]
jsonpath "$" count >= 4

GET {{BOOKINGS_URL}}/hotels?room_id={{room_id}}&status=cancelled
Authorization: Bearer {{mgr_access}}
HTTP 200
[Asserts]
jsonpath "$" count == 1

GET {{BOOKINGS_URL}}/hotels?hotel_id={{hotel_id}}&room_id={{room_id}}
Authorization: Bearer {{mgr_access}}
HTTP 400
[Asserts]
jsonpath "$.error.code" == "validation_failed"

GET {{BOOKINGS_URL}}/hotels/{{booking_id}}
Authorization: Bearer {{mgr_access}}
HTTP 200
[Asserts]
jsonpath "$.status" == "cancelled"
