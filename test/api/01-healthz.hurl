# Readiness probe. Registered ahead of the rate limiter, so it must answer even
# when the API budget for this IP is exhausted.

GET {{BASE_URL}}/healthz

HTTP 200
[Asserts]
header "Content-Type" contains "application/json"
jsonpath "$.status" == "ok"
