#!/usr/bin/env python3
import json, urllib.request

r = urllib.request.urlopen("http://localhost:8080/api/normative-tasks", timeout=120)
data = json.loads(r.read())
print(f"Count: {len(data)}")
if data:
    t = data[0]
    print(f"First: {t['id']} - {t['title'][:60]}")
    print(f"dorItems: {len(t.get('dorItems', []))}")
    print(f"dodItems: {len(t.get('dodItems', []))}")
    print(f"coeffs: {len(t.get('scalingCoefficients', []))}")
