"""Phoenix trace retention: Phoenix 8.x has no built-in retention policy.

Every PHOENIX_RETENTION_INTERVAL_HOURS it calls the clearProject mutation with
endTime = now - PHOENIX_RETENTION_DAYS for each project; Phoenix deletes the
traces (spans and annotations cascade). SQLite reuses the freed pages, so the
database stops growing once it holds a full retention window.
"""

import json
import os
import sys
import time
import urllib.request
from datetime import datetime, timedelta, timezone

URL = os.environ.get("PHOENIX_GRAPHQL_URL", "http://phoenix:6006/graphql")
DAYS = float(os.environ.get("PHOENIX_RETENTION_DAYS", "7"))
INTERVAL = float(os.environ.get("PHOENIX_RETENTION_INTERVAL_HOURS", "6")) * 3600


def gql(query, variables=None):
    body = json.dumps({"query": query, "variables": variables or {}}).encode()
    req = urllib.request.Request(URL, body, {"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=300) as resp:
        data = json.load(resp)
    if data.get("errors"):
        raise RuntimeError(data["errors"])
    return data["data"]


def purge():
    cutoff = (datetime.now(timezone.utc) - timedelta(days=DAYS)).isoformat()
    projects = gql("{ projects(first: 1000) { edges { node { id name } } } }")
    for edge in projects["projects"]["edges"]:
        node = edge["node"]
        gql(
            "mutation($input: ClearProjectInput!) { clearProject(input: $input) { __typename } }",
            {"input": {"id": node["id"], "endTime": cutoff}},
        )
        print(f"purged project {node['name']!r}: traces before {cutoff}", flush=True)


while True:
    try:
        purge()
    except Exception as exc:  # Phoenix may be restarting; retry next cycle.
        print(f"retention failed: {exc}", file=sys.stderr, flush=True)
    time.sleep(INTERVAL)
