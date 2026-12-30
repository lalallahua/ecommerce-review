"""Run against local demo services after seeding. Creates two new reviews."""
import base64
import json
import os
import time
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import Request, urlopen


def request(path, body=None, token="", port=8482, expect=200):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    data = json.dumps(body).encode() if body is not None else None
    req = Request(f"http://127.0.0.1:{port}{path}", data, headers)
    try:
        response = urlopen(req, timeout=8)
    except HTTPError as exc:
        response = exc
    with response:
        result = json.load(response)
        assert response.status == expect, (path, response.status, result.get("message"))
        return result


def login(role):
    return request("/v1/user/login", {"username": "demo_" + role, "password": password})["token"]


def claims(token):
    return json.loads(base64.urlsafe_b64decode(token.split(".")[1] + "==="))


def exercise(decision):
    order = str(time.time_ns())
    body = dict(orderID=order, storeID=store, userID="42", content="物流准时，包装完好",
                score=5, expressScore=5, serviceScore=4, anonymous=True)
    review = request("/v1/review", body, customer)["reviewInfo"]
    rid = review["reviewID"]
    assert review["userID"] == claims(customer)["user_id"] and review["status"] == 10
    request("/v1/review", body, customer, expect=409)
    audit = dict(reviewID=rid, status=20, opReason="内容合规")
    request("/v1/review/audit", audit, customer, expect=403)
    request("/o/v1/review/audit", audit, reviewer, 8484)
    request("/v1/review/audit", audit, reviewer, expect=409)
    row = request("/v1/reviews?page=1&size=8&sortBy=SORT_BY_SCORE", token=merchant)["list"][0]
    assert row["reviewID"] == rid and int(row.get("userID", 0)) == 0
    reply = dict(reviewID=rid, storeID=store, content="感谢反馈")
    request("/v1/review/reply", dict(reply, storeID="1"), merchant, expect=403)
    request("/b/v1/review/reply", reply, merchant, 8483)
    request("/v1/review/reply", reply, merchant, expect=409)
    appeal = request("/b/v1/review/appeal", dict(reply, reason="信息有误"), merchant, 8483)
    pending = request("/v1/appeals/status?status=10", token=reviewer)["list"]
    assert pending[0]["appealID"] == appeal["appealID"]
    request("/o/v1/appeal/audit", dict(appealID=appeal["appealID"], status=decision,
                                      opReason="复核完成"), reviewer, 8484)
    final = request("/v1/review/" + rid, token=customer)["reviewInfo"]
    assert final["status"] == (40 if decision == 20 else 20)
    assert final["reply"] == reply["content"]
    print("review", rid, "appeal", decision, "final", final["status"])


if __name__ == "__main__":
    password = os.getenv("DEMO_PASSWORD") or next(
        line.split("=", 1)[1] for line in Path(".env").read_text(encoding="utf-8").splitlines()
        if line.startswith("DEMO_PASSWORD="))
    customer, merchant, reviewer = map(login, ["customer", "merchant", "reviewer"])
    store = claims(merchant)["store_id"]
    print("store", store)
    request("/v1/reviews", expect=401)
    request("/v1/user/list?limit=10", token=reviewer)
    exercise(20)
    exercise(30)
    print("OK")
