#!/usr/bin/env python3
import os, psycopg2

url = os.environ["DATABASE_URL"].replace(":6543/", ":5432/")
print(f"Connecting...", flush=True)

conn = psycopg2.connect(url + "?sslmode=require", connect_timeout=10)
conn.autocommit = True
cur = conn.cursor()
print("Connected (autocommit)", flush=True)

# Test simple SELECT
cur.execute("SELECT 1")
print("SELECT OK", flush=True)

# Test existing difficulty_levels
cur.execute("SELECT name FROM difficulty_levels ORDER BY sort_order")
rows = cur.fetchall()
print(f"Existing levels: {[r[0] for r in rows]}", flush=True)

# Test simple INSERT
cur.execute("INSERT INTO categories (name) VALUES (%s) ON CONFLICT DO NOTHING", ("AutoTest Cat",))
print("INSERT OK", flush=True)

# Test DELETE
cur.execute("DELETE FROM categories WHERE name LIKE 'AutoTest%'")
print(f"DELETE OK, rows: {cur.rowcount}", flush=True)

cur.close()
conn.close()
print("Closed", flush=True)
