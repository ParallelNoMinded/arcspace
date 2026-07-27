#!/usr/bin/env python3
"""Test various connection methods to Supabase."""
import os, psycopg2, time

url = os.environ["DATABASE_URL"]
pw = "a1n2d3r4e5i6"
user = "postgres.pzjnqwyeqjugbmvacpok"
project = "pzjnqwyeqjugbmvacpok"

methods = [
    # 1. Pooler session mode (port 6543) with SSL
    f"postgresql://{user}:{pw}@aws-0-eu-west-3.pooler.supabase.com:6543/postgres?sslmode=require",
    # 2. Pooler transaction mode (port 5432) with SSL
    f"postgresql://{user}:{pw}@aws-0-eu-west-3.pooler.supabase.com:5432/postgres?sslmode=require",
    # 3. Pooler session mode without SSL
    f"postgresql://{user}:{pw}@aws-0-eu-west-3.pooler.supabase.com:6543/postgres",
    # 4. Pooler transaction mode without SSL
    f"postgresql://{user}:{pw}@aws-0-eu-west-3.pooler.supabase.com:5432/postgres",
]

for i, test_url in enumerate(methods):
    print(f"\n--- Test {i+1}: {test_url[:80]}...", flush=True)
    try:
        conn = psycopg2.connect(test_url, connect_timeout=10)
        print("  Connected", flush=True)
        cur = conn.cursor()

        cur.execute("SELECT 1")
        print("  SELECT OK", flush=True)

        cur.execute("BEGIN")
        cur.execute("INSERT INTO categories (name) VALUES (%s) ON CONFLICT DO NOTHING", (f"TestConn{i+1}",))
        conn.commit()
        print("  INSERT + COMMIT OK", flush=True)

        cur.execute("DELETE FROM categories WHERE name LIKE 'TestConn%'")
        conn.commit()
        print("  DELETE + COMMIT OK", flush=True)

        cur.close()
        conn.close()
        print("  All OK", flush=True)
    except Exception as e:
        print(f"  FAILED: {type(e).__name__}: {e}", flush=True)
