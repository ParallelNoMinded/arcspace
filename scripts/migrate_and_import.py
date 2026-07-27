#!/usr/bin/env python3
"""
Run SQL migration 003_full_schema.sql, then import Excel data.
Usage:
    set DATABASE_URL=postgresql://...
    python scripts/migrate_and_import.py
"""

import os
import sys

import psycopg2

MIGRATION_PATH = os.path.join(
    os.path.dirname(__file__), "..", "backend", "migrations", "003_full_schema.sql"
)
DATABASE_URL = os.getenv("DATABASE_URL")


def run_migration():
    if not os.path.exists(MIGRATION_PATH):
        print(f"ERROR: migration file not found: {MIGRATION_PATH}")
        sys.exit(1)

    with open(MIGRATION_PATH, "r", encoding="utf-8") as f:
        sql = f.read()

    print(f"Connecting to Supabase...")
    conn = psycopg2.connect(DATABASE_URL)
    conn.autocommit = False
    cur = conn.cursor()
    try:
        cur.execute(sql)
        conn.commit()
        print("Migration 003_full_schema.sql executed successfully.")
    except Exception as e:
        conn.rollback()
        print(f"Migration ERROR: {e}")
        sys.exit(1)
    finally:
        cur.close()
        conn.close()


if __name__ == "__main__":
    if not DATABASE_URL:
        print("ERROR: DATABASE_URL environment variable not set")
        sys.exit(1)

    print("=== Step 1: Running SQL migration ===")
    run_migration()

    print("\n=== Step 2: Importing Excel data ===")
    from import_excel_to_supabase import main
    main()

    print("\n=== Done ===")
