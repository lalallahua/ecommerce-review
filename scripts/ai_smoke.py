"""Live Qwen acceptance test. Uses a fresh account and only synthetic reviews."""
import json
import os
import secrets
import time
from pathlib import Path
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
            return
        time.sleep(1)
    raise TimeoutError("Review still pending. Check ENABLE_AI and the service logs.")


def main():
    password = os.getenv("DEMO_PASSWORD") or next(
        line.split("=", 1)[1] for line in Path(".env").read_text(encoding="utf-8").splitlines()
        if line.startswith("DEMO_PASSWORD="))
    merchant = post("/v1/user/login", dict(username="demo_merchant", password=password))
    store = claims(merchant["token"])["store_id"]
    user = dict(username="aitest" + secrets.token_hex(5), password=secrets.token_hex(10))
    post("/v1/user/register", dict(user, email="aitest@example.com", role="customer"))
    token = post("/v1/user/login", user)["token"]
    answer = post("/ai/v1/agent/process", {"query": "请用一句话描述怎样写出有用的商品评价。"}, token)
    assert answer["finalAnswer"], answer
    print(answer["finalAnswer"])

    moderate("蓝色陶瓷杯包装结实，杯盖密封很好，快递提前一天送到。", 20, store, token)
    moderate("推广广告，扫码加微信领取高额返现，点击 https://example.invalid/promo 立即抢购！", 30, store, token)
    query = "请使用 ListMyReviews 工具查看我发表的评价，概括商品体验。"
    result = post("/ai/v1/agent/process", {"query": query}, token)
    tool = result["toolCall"]
    assert tool and tool["toolName"] == "ListMyReviews", result
    summary = post("/ai/v1/agent/call_tool", dict(tool, originalQuery=query), token)["result"]
    assert "杯" in summary and not summary.startswith("[{"), summary
    print(summary)


if __name__ == "__main__":
    main()
