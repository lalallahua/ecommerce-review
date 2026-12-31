"""Exercise the local review UI in a real browser. Run after seeding, with manual review on 8482."""
import argparse
import os
import re
import secrets
import time
from pathlib import Path

from playwright.sync_api import expect, sync_playwright

ROOT = Path(__file__).resolve().parents[1]
SHOTS = ROOT / ".local" / "browser"
HOME = "http://127.0.0.1:8482/"
DESKTOP = {"width": 1366, "height": 900}
MOBILE = {"width": 390, "height": 844}


def capture(page, name):
    expect(page.locator("#notice")).to_be_hidden()
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth"), name
    page.screenshot(path=SHOTS / f"{name}.png", full_page=True, animations="disabled")


def login(page, username, password, register=None):
    if register:
        page.locator("#toggle").click()
        page.locator("[name=role]").select_option(register)
        page.locator("[name=email]").fill("browser@example.com")
    page.locator("[name=username]").fill(username)
    page.locator("[name=password]").fill(password)
    page.locator("#submit").click()
    expect(page.locator("#who")).to_contain_text(username)
    expect(page.locator("#page")).to_have_text("第 1 页")


def search(page, word):
    page.locator("#keyword").fill(word)
    with page.expect_response("**/v1/reviews?*"):
        page.get_by_role("button", name="查询").click()


def act(page, card, action, *answers):
    responses = iter(answers)

    def answer(dialog):
        dialog.accept(next(responses))

    page.on("dialog", answer)
    with page.expect_response(lambda r: r.request.method == "POST") as response:
        card.get_by_role("button", name=action, exact=True).click()
    page.remove_listener("dialog", answer)
    assert response.value.ok, (action, response.value.status)
    expect(page.locator("#notice")).to_have_text("操作成功")


def submit(page, store, text, score):
    page.locator("[name=orderID]").fill(str(time.time_ns()))
    page.locator("[name=storeID]").fill(store)
    page.locator("[name=score]").select_option(str(score))
    page.locator("[name=content]").fill(text)
    page.locator("[name=anonymous]").check()
    page.get_by_role("button", name="提交评价").click()
    item = page.locator("article").filter(has_text=text)
    expect(item.locator(".badge")).to_have_text("待审核")
    return item


def exercise(browser, ai, errors):
    def open_page(url=HOME, mobile=False):
        page = browser.new_page(locale="zh-CN", viewport=MOBILE if mobile else DESKTOP,
                                is_mobile=mobile, has_touch=mobile)
        page.set_default_timeout(10000)
        page.on("pageerror", lambda e: errors.append(str(e)))
        page.on("response", lambda r: errors.append(f"{r.status} {r.url}") if r.status >= 400 else None)
        page.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)
        page.goto(url)
        return page

    customer = open_page()
    for width in [320, 820, 1366]:
        customer.set_viewport_size({"width": width, "height": 900})
        assert customer.locator(".hero h1").evaluate(
            "el => el.offsetHeight <= Math.ceil(parseFloat(getComputedStyle(el).lineHeight))"
        ), f"Wrapped login heading at {width}px"
        capture(customer, f"login-{width}")
    mobile = open_page(mobile=True)
    capture(mobile, "login-mobile")
    merchant, operator = open_page(), open_page()
    tag = secrets.token_hex(3)
    password = secrets.token_hex(10)
    demo = os.getenv("DEMO_PASSWORD") or next(
        line.split("=", 1)[1] for line in (ROOT / ".env").read_text(encoding="utf-8").splitlines()
        if line.startswith("DEMO_PASSWORD="))
    login(merchant, "青禾小店" + tag, password, "merchant")
    store = re.search(r"\d+", merchant.locator("#store").inner_text()).group()
    login(customer, "小满" + tag, password, "customer")
    login(operator, "demo_reviewer", demo)
    print("Registration, login and role dashboards OK", flush=True)

    first = "蓝色保温杯握感很好，杯盖严实，通勤放在包里也不漏水。"
    second = "陶瓷杯颜色偏深，外包装有些压痕，希望增加缓冲材料。"
    first_card = submit(customer, store, first, 5)
    second_card = submit(customer, store, second, 3)
    capture(customer, "customer")
    search(operator, "杯")
    pending = operator.locator("article").filter(has_text=store)
    expect(pending).to_have_count(2)
    capture(operator, "operator")
    for text in [first, second]:
        item = pending.filter(has_text=text)
        act(operator, item, "通过", "符合发布要求")
        expect(item).to_have_count(0)
    print("Two anonymous reviews submitted and published", flush=True)

    search(merchant, "杯")
    merchant.locator("#sort").select_option("1")
    search(merchant, "杯")
    cards = merchant.locator("article")
    expect(cards.first).to_contain_text(first)
    act(merchant, cards.first, "回复", "感谢分享，祝您使用愉快！")
    expect(cards.first.locator("blockquote")).to_contain_text("感谢分享")
    capture(merchant, "merchant")
    merchant.locator("#sort").select_option("2")
    search(merchant, "陶瓷")
    expect(cards).to_have_count(1)
    expect(cards.first).to_contain_text(second)
    act(merchant, cards.first, "发起申诉", "商品不符", "该订单商品并非陶瓷杯。")
    operator.locator("#appeals").click()
    appeal = operator.locator("article").filter(has_text=store)
    expect(appeal).to_contain_text("商品不符")
    capture(operator, "appeal")
    act(operator, appeal, "通过", "订单信息不符")
    expect(appeal).to_have_count(0)
    search(merchant, "")
    expect(cards).to_have_count(1)
    expect(cards.first).to_contain_text(first)
    act(merchant, cards.first, "发起申诉", "订单存疑", "请再次核对订单。")
    operator.locator("#appeals").click()
    expect(appeal).to_contain_text("订单存疑")
    act(operator, appeal, "驳回", "信息一致，保留评价")
    expect(appeal).to_have_count(0)
    customer.reload()
    expect(first_card.locator(".badge")).to_have_text("已发布")
    expect(first_card.locator("blockquote")).to_contain_text("感谢分享")
    expect(second_card.locator(".badge")).to_have_text("已隐藏")
    capture(customer, "customer-final")
    print("Sorting, search, reply, both appeal outcomes and session reload OK", flush=True)

    login(mobile, "小满" + tag, password)
    expect(mobile.locator("article")).to_have_count(2)
    capture(mobile, "customer-mobile")
    mobile.set_viewport_size({"width": 320, "height": 640})
    capture(mobile, "customer-narrow")
    mobile.get_by_role("button", name="退出登录").tap()
    expect(mobile.locator("#access")).to_be_visible()
    print("Mobile login, review display and logout OK", flush=True)

    if ai:
        assistant = open_page("http://127.0.0.1:8582/")
        login(assistant, "小满" + tag, password)
        assistant.locator("summary").click()
        assistant.locator("[name=query]").fill("请用 ListMyReviews 查询我写过的评价，概括杯子的使用体验。")
        with assistant.expect_response("**/ai/v1/agent/call_tool", timeout=65000):
            assistant.get_by_role("button", name="发送").click()
        expect(assistant.locator("#askResult")).to_contain_text("杯")
        expect(assistant.locator("#askResult")).not_to_contain_text("**")
        capture(assistant, "ai")
        print("Live AI tool and summary OK", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--ai", action="store_true", help="Also test the paid Qwen instance on 8582")
    parser.add_argument("--channel", default="msedge", choices=["msedge", "chrome", "chromium"])
    args = parser.parse_args()
    SHOTS.mkdir(exist_ok=True, parents=True)
    errors = []
    with sync_playwright() as pw:
        browser = pw.chromium.launch(channel=args.channel, headless=True)
        print(args.channel, browser.version, flush=True)
        try:
            exercise(browser, args.ai, errors)
        finally:
            browser.close()
            print("Browser errors:", errors)
    assert not errors, errors
    print("PASS", SHOTS)
