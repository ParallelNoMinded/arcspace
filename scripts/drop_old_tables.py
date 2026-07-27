#!/usr/bin/env python3
"""Drop task_guardrails, task_recipes, task_bdd_scenarios tables if they exist."""
import os
from supabase import create_client

os.chdir(os.path.dirname(os.path.abspath(__file__)) + "/..")

SUPABASE_URL = "https://pzjnqwyeqjugbmvacpok.supabase.co"
KEY = "sb_secret_8Ehv7bLGOIxndGXF7L8thg_TW8AMHGk"
sb = create_client(SUPABASE_URL, KEY)

# Try to use the Supabase Rest API to execute raw SQL via /rest/v1/rpc/ 
# If that doesn't work, users need to run SQL in Supabase dashboard
for tbl in ["task_guardrails", "task_recipes", "task_bdd_scenarios"]:
    try:
        sb.table(tbl).select("id").limit(1).execute()
        print(f"{tbl} exists - needs manual DROP via Supabase SQL Editor")
    except Exception:
        print(f"{tbl} does not exist or access denied")
