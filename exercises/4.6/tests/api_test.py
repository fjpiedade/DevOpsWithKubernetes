"""Run against the frontend: python3 tests/api_test.py http://localhost:18081.
Creates one persistent test todo; does not delete existing data.
"""
import json
import sys
import urllib.error
import urllib.request

base = sys.argv[1].rstrip("/")


def request(method, path, body=None, expected=200):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(base + path, data=data, method=method,
                                 headers={"Content-Type": "application/json"})
    try:
        response = urllib.request.urlopen(req, timeout=15)
    except urllib.error.HTTPError as error:
        response = error
    with response:
        payload = response.read()
        assert response.code == expected, (method, path, response.code, payload)
        return json.loads(payload) if expected in (200, 201) else None


before = request("GET", "/todos")
assert all(isinstance(todo["done"], bool) for todo in before)
todo = request("POST", "/todos", {"text": "Exercise 4.6 persistence verification"}, 201)
assert todo["done"] is False
path = f'/todos/{todo["id"]}'
for done in (True, True, False, True):
    updated = request("PUT", path, {"done": done})
    assert updated == dict(todo, done=done)
for invalid in ({}, {"done": None}, {"done": "true"}, {"done": True, "text": "x"}):
    request("PUT", path, invalid, 400)
request("PUT", "/todos/invalid", {"done": True}, 400)
request("PUT", "/todos/2147483647", {"done": True}, 404)
request("POST", path, {"done": True}, 405)
after = request("GET", "/todos")
assert {t["id"]: t for t in after if t["id"] != todo["id"]} == {t["id"]: t for t in before}
assert next(t for t in after if t["id"] == todo["id"])["done"] is True
print(f'PASS: create, complete, idempotency, reopen, validation, existing data; persistence todo ID={todo["id"]}')
