#!/usr/bin/env python3
import os, sys, psycopg2

url = os.environ["DATABASE_URL"].replace(":6543/", ":5432/")
print(f"Connecting to {url}")

# Try with sslmode
try:
    conn = psycopg2.connect(url + "?sslmode=require", connect_timeout=10)
    print("SSL connect OK", flush=True)
except Exception as e:
    print(f"SSL failed: {e}", flush=True)
    conn = psycopg2.connect(url, connect_timeout=10)
    print("Direct connect OK", flush=True)

cur = conn.cursor()
cur.execute("SELECT 1")
print("SELECT 1 OK", flush=True)

cur.execute(
    "INSERT INTO difficulty_levels (name, sort_order) VALUES (%s, %s) "
    "ON CONFLICT (name) DO UPDATE SET sort_order = EXCLUDED.sort_order RETURNING id",
    ("Test3", 99),
)
row = cur.fetchone()
print(f"INSERT RETURNING: {row}", flush=True)
conn.commit()
print("COMMIT OK", flush=True)

cur.execute("DELETE FROM difficulty_levels WHERE name LIKE 'Test%'")
conn.commit()
print("CLEANUP OK", flush=True)

cur.close()
conn.close()
