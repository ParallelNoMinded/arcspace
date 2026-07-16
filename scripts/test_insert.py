#!/usr/bin/env python3
import os, psycopg2

# Test simple insert
conn = psycopg2.connect(os.environ["DATABASE_URL"])
print("Connected")
cur = conn.cursor()

# Check categories
cur.execute("SELECT COUNT(*) FROM categories")
print(f"Categories count: {cur.fetchone()[0]}")

# Check difficulty_levels
cur.execute("SELECT COUNT(*) FROM difficulty_levels")
print(f"Difficulty levels count: {cur.fetchone()[0]}")

# Try inserting a category
try:
    cur.execute("INSERT INTO categories (name) VALUES (%s) ON CONFLICT DO NOTHING", ("Test Import",))
    conn.commit()
    print("Insert OK")
except Exception as e:
    conn.rollback()
    print(f"Insert error: {e}")

cur.close()
conn.close()
print("Done")
