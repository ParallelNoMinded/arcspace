#!/usr/bin/env python3
"""
Import Excel "Таблица трудозатрат.xlsx" into Supabase.

Usage:
    pip install openpyxl psycopg2-binary python-dotenv
    python scripts/import_excel_to_supabase.py
"""

import os
import re
import sys

import openpyxl
import psycopg2
import psycopg2.extras

EXCEL_PATH = os.path.join(os.path.dirname(__file__), "..", "Таблица трудозатрат.xlsx")
DATABASE_URL = os.getenv("DATABASE_URL")

if not DATABASE_URL:
    print("ERROR: DATABASE_URL environment variable not set")
    print("Set it via: $env:DATABASE_URL='postgresql://...'")
    sys.exit(1)

# Use direct connection (port 5432) instead of pooler (port 6543)
# Pooler closes connections on COMMIT with DML
DATABASE_URL = DATABASE_URL.replace(":6543/", ":5432/")

# Sheet names mapped to canonical categories
# Some sheets have non-standard names with special chars; map them explicitly
CATEGORY_MAP = {
    "DevOps Kubernetes Cloud": "DevOps Kubernetes Cloud",
    "DevOps Kubernetes On-premise": "DevOps Kubernetes On-premise",
    "DevOps Сборка образов": "DevOps Сборка образов",
    "DevOps Security": "DevOps Security",
    "DevOps Monitoring": "DevOps Monitoring",
    "DevOps Backup": "DevOps Backup",
    "DevOps CICD": "DevOps CICD",
    "DevOps Платформа как сервис": "DevOps Платформа как сервис",
    "DevOps Network": "DevOps Network",
    "DevOps LLM Inference": "DevOps LLM Inference",
    "DevOps Keycloack": "DevOps Keycloack",
    "Backend SSO и аутентификация": "Backend SSO и аутентификация",
    "Backend Kafka": "Backend Kafka",
    "Backend Rabbit": "Backend Rabbit",
    "Backend PostgreSQL": "Backend PostgreSQL",
    "Backend Langgraph": "Backend Langgraph",
    "Backend Managed RAG": "Backend Managed RAG",
    "Backend on-prem RAG": "Backend on-prem RAG",
    "Backend Telephony Yandex Agents": "Backend Telephony Yandex Agents",
    "Backend Telephony Self-hosted": "Backend Telephony Self-hosted",
    "Backend Bitrix": "Backend Bitrix",
    "Backend Max": "Backend Max",
    "Backend Telegram": "Backend Telegram",
    "Backend 1C": "Backend 1C",
    "Backend ETL": "Backend ETL",
    "Backend OpenWebUI": "Backend OpenWebUI",
    "Backend MCP": "Backend MCP",
    "Backend Web Parsing": "Backend Web Parsing",
    "DS OCR": "DS OCR",
    "DS Doc Parsing": "DS Doc Parsing",
    "DS Промптинг": "DS Промптинг",
    "DS Agents": "DS Agents",
    "QA": "QA",
}

# Difficulty level name based on column C values
DIFFICULTY_MAP = {
    "Базовый": "Базовый",
    "С опциями": "С опциями",
    "Продвинутый": "Продвинутый",
}


def parse_scaling_coefficients(raw):
    """Parse column K value like 'x1.4 за каждые 50 вопросов; x1.3 при количестве...'
    Returns list of (multiplier, description) tuples."""
    if not raw or not isinstance(raw, str):
        return []
    raw = raw.strip()
    if not raw:
        return []

    results = []
    # Split by semicolon for multiple coeffs
    parts = [p.strip() for p in re.split(r";\s*", raw) if p.strip()]
    for part in parts:
        m = re.match(r"x([\d.]+)\s*(.*)", part.strip())
        if m:
            multiplier = float(m.group(1))
            desc = m.group(2).strip()
            results.append((multiplier, desc))
    return results


def parse_hours(value):
    """Parse hours from cell, handling strings like '0.5' and datetime errors."""
    if value is None:
        return 0.0
    if isinstance(value, (int, float)):
        return float(value)
    if isinstance(value, str):
        value = value.strip().replace(",", ".")
        try:
            return float(value)
        except ValueError:
            return 0.0
    return 0.0


def parse_difficulty(value):
    """Map column C values to difficulty level name."""
    if value is None:
        return "Базовый"
    v = str(value).strip()
    if v in DIFFICULTY_MAP:
        return v
    # Fuzzy match
    if "базов" in v.lower():
        return "Базовый"
    if "опци" in v.lower():
        return "С опциями"
    if "продвин" in v.lower():
        return "Продвинутый"
    return "Базовый"


def main():
    print(f"  Loading Excel from {EXCEL_PATH}...", flush=True)
    wb = openpyxl.load_workbook(EXCEL_PATH, data_only=True)
    print(f"  Sheets: {len(wb.sheetnames)}", flush=True)

    print(f"  Connecting to Supabase (direct, SSL)...", flush=True)
    try:
        conn = psycopg2.connect(DATABASE_URL + "?sslmode=require", connect_timeout=10)
    except Exception:
        print(f"  SSL connect failed, trying without SSL...", flush=True)
        conn = psycopg2.connect(DATABASE_URL, connect_timeout=10)
    conn.autocommit = True
    cur = conn.cursor()
    print(f"  Connected (autocommit).", flush=True)

    try:
        # ---------------------------------------------------------------
        # 1. Ensure reference data exists
        # ---------------------------------------------------------------
        print(f"  Ensuring difficulty levels...", flush=True)
        difficulty_ids = {}
        for name, order in [("Базовый", 1), ("С опциями", 2), ("Продвинутый", 3)]:
            cur.execute("SELECT id FROM difficulty_levels WHERE name = %s", (name,))
            row = cur.fetchone()
            if row:
                difficulty_ids[name] = row[0]
            else:
                cur.execute(
                    "INSERT INTO difficulty_levels (name, sort_order) VALUES (%s, %s) RETURNING id",
                    (name, order),
                )
                difficulty_ids[name] = cur.fetchone()[0]
        print(f"  Difficulty levels OK: {difficulty_ids}", flush=True)

        # ---------------------------------------------------------------
        # 2. Insert/update categories from sheets
        # ---------------------------------------------------------------
        print(f"  Ensuring categories...", flush=True)
        category_ids = {}
        for idx, (sheet_name, cat_name) in enumerate(CATEGORY_MAP.items()):
            cur.execute("SELECT id FROM categories WHERE name = %s", (cat_name,))
            row = cur.fetchone()
            if row:
                category_ids[sheet_name] = row[0]
            else:
                cur.execute(
                    "INSERT INTO categories (name) VALUES (%s) RETURNING id",
                    (cat_name,),
                )
                category_ids[sheet_name] = cur.fetchone()[0]
            if (idx + 1) % 10 == 0:
                print(f"    {idx + 1}/{len(CATEGORY_MAP)} categories checked", flush=True)
        print(f"  Categories OK: {len(category_ids)}", flush=True)

        # ---------------------------------------------------------------
        # 3. Process each sheet
        # ---------------------------------------------------------------
        total_tasks = 0
        for sheet_name in wb.sheetnames:
            canonical_name = sheet_name
            # Try to find a match in CATEGORY_MAP
            matched_key = None
            for key in CATEGORY_MAP:
                if key == sheet_name or key.startswith(sheet_name[:10]):
                    matched_key = key
                    break
            if not matched_key:
                continue

            cat_id = category_ids.get(matched_key)
            if not cat_id:
                continue

            ws = wb[sheet_name]
            for row in ws.iter_rows(min_row=2, values_only=True):
                task_id = row[0]  # col A
                if task_id is None:
                    continue
                task_id = str(task_id).strip()
                if not task_id:
                    continue

                # Parse columns
                category_name = row[1]  # col B
                difficulty_raw = row[2]  # col C
                title = row[3] if row[3] else ""  # col D
                base_hours = parse_hours(row[4])  # col E
                dor = str(row[5]) if row[5] else ""  # col F
                dod = str(row[6]) if row[6] else ""  # col G
                risks_blockers = str(row[7]) if row[7] else ""  # col H
                scale_description = str(row[8]) if row[8] else ""  # col I
                support_hours = parse_hours(row[9])  # col J
                k_raw = str(row[10]) if row[10] else None  # col K

                # Difficulty level
                diff_name = parse_difficulty(difficulty_raw)
                diff_id = difficulty_ids[diff_name]

                # If title is empty, task_id is still set - this is probably an empty row
                if not title:
                    continue

                total_tasks += 1

                # Upsert normative_tasks
                cur.execute(
                    """
                    INSERT INTO normative_tasks
                        (id, title, category_id, difficulty_level_id, base_hours,
                         dor, dod, risks_blockers, scale_description,
                         support_hours_monthly, sheet_name)
                    VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s)
                    ON CONFLICT (id) DO UPDATE SET
                        title = EXCLUDED.title,
                        category_id = EXCLUDED.category_id,
                        difficulty_level_id = EXCLUDED.difficulty_level_id,
                        base_hours = EXCLUDED.base_hours,
                        dor = EXCLUDED.dor,
                        dod = EXCLUDED.dod,
                        risks_blockers = EXCLUDED.risks_blockers,
                        scale_description = EXCLUDED.scale_description,
                        support_hours_monthly = EXCLUDED.support_hours_monthly,
                        sheet_name = EXCLUDED.sheet_name
                    """,
                    (
                        task_id, title, cat_id, diff_id, base_hours,
                        dor, dod, risks_blockers, scale_description,
                        support_hours, canonical_name,
                    ),
                )

                # Upsert scaling coefficients
                coeffs = parse_scaling_coefficients(k_raw)
                if coeffs:
                    # Delete old coefficients for this task, insert new
                    cur.execute(
                        "DELETE FROM task_scaling_coefficients WHERE task_id = %s",
                        (task_id,),
                    )
                    for idx, (multiplier, desc) in enumerate(coeffs):
                        cur.execute(
                            """
                            INSERT INTO task_scaling_coefficients
                                (task_id, multiplier, description, sort_order)
                            VALUES (%s, %s, %s, %s)
                            """,
                            (task_id, multiplier, desc, idx + 1),
                        )

            print(f"  {canonical_name}: processed", flush=True)

        print(f"\nDone. Imported {total_tasks} tasks.")

    except Exception as e:
        print(f"ERROR: {e}")
        raise
    finally:
        cur.close()
        conn.close()


if __name__ == "__main__":
    main()
