"""Publish Canal-shaped test events through a real Kafka broker and verify Elasticsearch."""
import json
import subprocess
import time
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import Request, urlopen

ROOT = Path(__file__).resolve().parents[1]
ES = "http://127.0.0.1:9200/review"
TOPIC = "reviewdb_review_info"
BROKER = "kafka:9092"
REVIEW_ID = str(time.time_ns())


def kafka(tool, *args, data=None):
    return subprocess.run(
        ["docker", "compose", "-f", "compose.search.yaml", "exec", "-T", "kafka",
         f"/opt/kafka/bin/kafka-{tool}.sh", "--bootstrap-server", BROKER, *args],
        input=data, cwd=ROOT, check=True, stdout=subprocess.PIPE, timeout=45,
    ).stdout.decode()


def send(event, row):
    payload = {"table": "review_info", "type": event, "isDdl": False, "data": [row]}
    kafka("console-producer", "--topic", TOPIC, "--producer-property", "acks=all",
          data=(json.dumps(payload) + "\n").encode())


def elastic(path, body=None):
    request = Request(ES + path, json.dumps(body).encode() if body is not None else None,
                      headers={"Content-Type": "application/json"})
    try:
        with urlopen(request, timeout=5) as response:
            return json.load(response)
    except HTTPError as exc:
        if exc.code != 404:
            raise
        return json.load(exc)


def wait_for_document(expected):
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        record = elastic("/_doc/" + REVIEW_ID)
        if expected is None:
            if record.get("found") is False:
                return
        elif record.get("_source") == expected:
            return
        time.sleep(0.5)
    raise TimeoutError(f"Missing expected document state for {REVIEW_ID}, check review-job")


def search():
    elastic("/_refresh")
    filters = [
        {"ids": {"values": [REVIEW_ID]}},
        {"term": {"status": 20}},
        {"range": {"score": {"gte": 4}}},
        {"match_phrase": {"content": "蓝色杯子"}},
    ]
    return elastic("/_search", {"query": {"bool": {"filter": filters}}})["hits"]["hits"]


def main():
    row = {"review_id": REVIEW_ID, "status": "10", "score": "5", "content": "测试杯子包装完好"}
    send("INSERT", row)
    wait_for_document(row)
    print("INSERT", REVIEW_ID, flush=True)
    row.update(status="20", content="蓝色杯子包装完好")
    send("UPDATE", row)
    wait_for_document(row)
    assert [hit["_source"] for hit in search()] == [row]
    print("UPDATE and search OK", flush=True)
    send("DELETE", row)
    wait_for_document(None)
    assert not search()
    print("DELETE OK", flush=True)
    offsets = kafka("consumer-groups", "--group", "review-job", "--describe")
    print(offsets)
    partitions = [line.split() for line in offsets.splitlines() if TOPIC in line]
    assert partitions and all(p[5] == "0" for p in partitions), "Consumer lag is not zero"


if __name__ == "__main__":
    main()
