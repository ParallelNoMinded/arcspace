#!/usr/bin/env python3
"""Cleanup: remove Test3, task_guardrails, task_recipes, task_bdd_scenarios"""
import os, sys
from supabase import create_client

os.chdir(os.path.dirname(os.path.abspath(__file__)) + "/..")
sys.stdout.reconfigure(line_buffering=True)

SUPABASE_URL = "https://pzjnqwyeqjugbmvacpok.supabase.co"
KEY = "sb_secret_8Ehv7bLGOIxndGXF7L8thg_TW8AMHGk"
sb = create_client(SUPABASE_URL, KEY)

# 1. Delete Test3 from difficulty_levels
res = sb.table("difficulty_levels").delete().eq("name", "Test3").execute()
print(f"Deleted Test3: {len(res.data) if res.data else 0} rows")

# 2. Drop task_guardrails table via PostgreSQL function
try:
    sb.rpc("exec_sql", {"sql": "DROP TABLE IF EXISTS task_guardrails CASCADE"}).execute()
    print("Dropped task_guardrails via RPC")
except Exception:
    print("RPC not available, need to drop manually")
    
# 3. Fetch and delete remaining rows in task_recipes / task_bdd_scenarios
for tbl in ["task_recipes", "task_bdd_scenarios"]:
    rows = sb.table(tbl).select("id").execute()
    if rows.data:
        ids = [r["id"] for r in rows.data]
        for i in range(0, len(ids), 50):
            chunk = ids[i:i+50]
            sb.table(tbl).delete().in_("id", chunk).execute()
        print(f"Cleared {len(ids)} rows from {tbl}")

print("Cleanup done")
