#!/usr/bin/env bash
# Read-only probe of Rocket Chat thread API for the ML Delivery plan (T0).
# Usage: rc_probe.sh [thread_id]   Prints only status codes and JSON structure, never tokens or message text.
set -euo pipefail
ENV="$(cd "$(dirname "$0")/../../.." && pwd)/.env"
g() { grep -E "^$1=" "$ENV" | head -1 | cut -d= -f2- | tr -d "\"' \r"; }
B=$(g ROCKETCHAT_BASE_URL); B=${B%/}; T=$(g ROCKETCHAT_API_KEY); I=$(g ROCKETCHAT_USER_ID)
OUT=${TMPDIR:-/tmp}/rc_probe; mkdir -p "$OUT"
get() { curl -s -m 30 -o "$OUT/$1.json" -w "$1: http %{http_code} %{content_type}\n" -H "X-Auth-Token: $T" -H "X-User-Id: $I" "$B/api/v1/$2"; }
shape() { python3 -I - "$OUT/$1.json" <<'PY'
import json,sys
try: d=json.load(open(sys.argv[1]))
except Exception as e: print("  not JSON:", open(sys.argv[1],errors="replace").read(120).replace("\n"," ")); sys.exit()
print("  keys:", list(d.keys()))
for k,v in d.items():
    if isinstance(v,list) and v and isinstance(v[0],dict): print(f"  {k}[{len(v)}] item keys:", sorted(v[0].keys())[:25])
for k in ("success","count","offset","total","error"):
    if k in d: print(f"  {k}:", d[k])
PY
}
get room "rooms.info?roomName=Opportunities"
RID=$(python3 -I -c "import json;print(json.load(open('$OUT/room.json')).get('room',{}).get('_id',''))")
echo "  room id length: ${#RID}"
get threads "chat.getThreadsList?rid=$RID&count=5"; shape threads
# Тред: аргумент или самый длинный из последних 100 (по tcount)
get threads100 "chat.getThreadsList?rid=$RID&count=100"
TM=${1:-$(python3 -I -c "import json;t=json.load(open('$OUT/threads100.json')).get('threads',[]);print(max(t,key=lambda x:x.get('tcount',0))['_id'] if t else '')" 2>/dev/null || true)}
if [ -n "$TM" ]; then
  python3 -I -c "import json;t=[x for x in json.load(open('$OUT/threads100.json')).get('threads',[]) if x['_id']=='$TM'];print('  thread tcount (from list):',t[0].get('tcount') if t else 'n/a')"
  get message "chat.getMessage?msgId=$TM"; python3 -I -c "
import json;d=json.load(open('$OUT/message.json'));m=d.get('message',{});print('  keys:',list(d.keys()));print('  message keys:',sorted(m.keys())[:25]);print('  has tmid:',bool(m.get('tmid')),'| has tcount:',m.get('tcount'))"
  get page1 "chat.getThreadMessages?tmid=$TM&count=100&offset=0"; shape page1
  get page2 "chat.getThreadMessages?tmid=$TM&count=100&offset=100"; shape page2
  python3 -I -c "
import json
a=json.load(open('$OUT/page1.json')).get('messages',[]);b=json.load(open('$OUT/page2.json')).get('messages',[])
ts=[m['ts'] for m in a]
print('  page1 n =',len(a),'| page2 n =',len(b),'| page1 ascending:',ts==sorted(ts),'| overlap ids:',len({m['_id'] for m in a}&{m['_id'] for m in b}))
print('  attachments keys seen:',sorted({k for m in a+b for k in m if k in ('attachments','file','files')}))"
fi
