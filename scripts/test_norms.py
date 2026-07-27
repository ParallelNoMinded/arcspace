import json, urllib.request
r = urllib.request.urlopen("http://localhost:8080/api/normative-tasks", timeout=180)
data = json.loads(r.read())
print(f"Tasks: {len(data)}")
t = data[0]
print(f"First: {t['id']} - {t['title'][:60]}")
print(f"  DOD: {len(t.get('dodItems',[]))}")
print(f"  DOR: {len(t.get('dorItems',[]))}")
print(f"  SC: {len(t.get('scalingCoefficients',[]))}")
# also check first few from end
t = data[-1]
print(f"Last: {t['id']} - {t['title'][:60]}")
