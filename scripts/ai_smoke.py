"""Live Qwen acceptance test. Uses a fresh account and only synthetic reviews."""
import json
import os
import secrets
import time
from urllib.request import Request, urlopen

from smoke import claims

BASE = os.getenv("REVIEW_AI_URL", "http://127.0.0.1:8482")


def post(path, body, token=""):
    req = Request(BASE + path, json.dumps(body).encode(),
                  {"Content-Type": "application/json", "Authorization": "Bearer " + token})
    with urlopen(req, timeout=35) as response:
        return json.load(response)


def moderate(content, expected, store, token):
    body = dict(orderID=str(time.time_ns()), storeID=store, content=content,
                score=5, serviceScore=4, expressScore=5, anonymous=True)
    rid = post("/v1/review", body, token)["reviewInfo"]["reviewID"]
    req = Request(BASE + "/v1/review/" + rid, headers={"Authorization": "Bearer " + token})
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        with urlopen(req, timeout=5) as response:
            status = json.load(response)["reviewInfo"]["status"]
        if status != 10:
            print("review", rid, "status", status)
            assert status == expected
            return rid
        time.sleep(1)
    raise TimeoutError("Review still pending. Check ENABLE_AI and the service logs.")


def register(role):
    user = dict(username="aitest" + secrets.token_hex(5), password=secrets.token_hex(10))
    post("/v1/user/register", dict(user, email="aitest@example.com", role=role))
    return post("/v1/user/login", user)["token"]


def main():
    merchant = register("merchant")
    store = claims(merchant)["store_id"]
    token = register("customer")
    answer = post("/ai/v1/agent/process", {"query": "请用一句话描述怎样写出有用的商品评价。"}, token)
    assert answer["finalAnswer"], answer
    print(answer["finalAnswer"])

    good = moderate("蓝色陶瓷杯包装结实，杯盖密封很好，快递提前一天送到。", 20, store, token)
    ad = moderate("推广广告，扫码加微信领取高额返现，点击 https://example.invalid/promo 立即抢购！", 30, store, token)
    query = "我最近写过哪些评价？请概括商品体验。"
    result = post("/ai/v1/agent/process", {"query": query}, token)
    assert result["toolCall"]["toolName"] == "ListMyReviews", result
    assert set(result["reviewIds"]) == {good, ad} and "杯" in result["finalAnswer"], result
    print("ListMyReviews", result["finalAnswer"])
    query = "检索本店正文包含“陶瓷杯”的 5 星评价，说说顾客对包装的看法。"
    result = post("/ai/v1/agent/process", {"query": query}, merchant)
    assert result["toolCall"]["toolName"] == "SearchReviews", result
    assert result["reviewIds"] == [good] and "包装" in result["finalAnswer"], result
    print("SearchReviews", result["toolCall"]["arguments"], result["finalAnswer"])


if __name__ == "__main__":
    main()
