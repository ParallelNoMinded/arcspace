#!/usr/bin/env python3
import os, psycopg2

conn = psycopg2.connect(os.environ["DATABASE_URL"])
cur = conn.cursor()
cur.execute("SELECT table_name FROM information_schema.tables WHERE table_schema='public' ORDER BY table_name")
tables = [t[0] for t in cur.fetchall()]
print("Existing tables:", tables)

# Check normative_tasks count
if "normative_tasks" in tables:
    cur.execute("SELECT COUNT(*) FROM normative_tasks")
    count = cur.fetchone()[0]
    print(f"normative_tasks rows: {count}")
    
    # Check column names
    cur.execute("SELECT column_name, data_type FROM information_schema.columns WHERE table_name='normative_tasks' ORDER BY ordinal_position")
    cols = cur.fetchall()
    print("normative_tasks columns:")
    for c in cols:
        print(f"  {c[0]} ({c[1]})")

cur.close()
conn.close()
