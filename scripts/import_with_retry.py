#!/usr/bin/env python3
"""
Import Excel into Supabase with connection retry logic.
Each batch uses a fresh connection.
"""
import os, sys, time, re
import openpyxl
import psycopg2

os.chdir(os.path.dirname(os.path.abspath(__file__)) + "/..")
sys.stdout.reconfigure(line_buffering=True)
sys.stderr.reconfigure(line_buffering=True)

EXCEL_PATH = "Таблица трудозатрат.xlsx"
DATABASE_URL = os.environ["DATABASE_URL"].replace(":6543/", ":5432/") + "?sslmode=require"


def get_conn():
    return psycopg2.connect(DATABASE_URL, connect_timeout=10)


# =============================================
# CATEGORY MAP
# =============================================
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


def parse_scaling_coefficients(raw):
    if not raw or not isinstance(raw, str):
        return []
    raw = raw.strip()
    if not raw:
        return []
    results = []
    parts = [p.strip() for p in re.split(r";\s*", raw) if p.strip()]
    for part in parts:
        m = re.match(r"x([\d.]+)\s*(.*)", part.strip())
        if m:
            results.append((float(m.group(1)), m.group(2).strip()))
    return results


def parse_hours(value):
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
    if value is None:
        return "Базовый"
    v = str(value).strip()
    if v in ("Базовый", "С опциями", "Продвинутый"):
        return v
    if "базов" in v.lower():
        return "Базовый"
    if "опци" in v.lower():
        return "С опциями"
    if "продвин" in v.lower():
        return "Продвинутый"
    return "Базовый"


def main():
    print(f"[{time.strftime('%H:%M:%S')}] Loading Excel...", flush=True)
    wb = openpyxl.load_workbook(EXCEL_PATH, data_only=True)
    print(f"  Sheets: {len(wb.sheetnames)}", flush=True)

    # --- STEP 1: Ensure reference data ---
    print(f"[{time.strftime('%H:%M:%S')}] Ensuring reference data...", flush=True)
    conn = get_conn()
    cur = conn.cursor()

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
    conn.commit()
    cur.close()
    conn.close()
    print(f"  Difficulty levels: {len(difficulty_ids)}", flush=True)

    # --- STEP 2: Ensure categories ---
    conn = get_conn()
    cur = conn.cursor()
    category_ids = {}
    for sheet_name, cat_name in CATEGORY_MAP.items():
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
    conn.commit()
    cur.close()
    conn.close()
    print(f"  Categories: {len(category_ids)}", flush=True)

    # --- STEP 3: Import tasks ---
    total_tasks = 0
    for sheet_idx, sheet_name in enumerate(wb.sheetnames):
        matched_key = None
        for key in CATEGORY_MAP:
            if key.startswith(sheet_name[:10]):
                matched_key = key
                break
        if not matched_key:
            continue

        cat_id = category_ids.get(matched_key)
        if not cat_id:
            continue

        ws = wb[sheet_name]
        batch = []

        for row in ws.iter_rows(min_row=2, values_only=True):
            task_id = row[0]
            if task_id is None:
                continue
            task_id = str(task_id).strip()
            if not task_id:
                continue

            title = row[3] if row[3] else ""
            if not title:
                continue

            diff_name = parse_difficulty(row[2])
            diff_id = difficulty_ids[diff_name]

            k_raw = str(row[10]) if row[10] else None
            coeffs = parse_scaling_coefficients(k_raw)

            batch.append({
                "id": task_id,
                "title": title,
                "cat_id": cat_id,
                "diff_id": diff_id,
                "base_hours": parse_hours(row[4]),
                "dor": str(row[5]) if row[5] else "",
                "dod": str(row[6]) if row[6] else "",
                "risks_blockers": str(row[7]) if row[7] else "",
                "scale_description": str(row[8]) if row[8] else "",
                "support_hours": parse_hours(row[9]),
                "sheet_name": matched_key,
                "coeffs": coeffs,
            })

        if not batch:
            continue

        # Process batch per sheet
        conn = get_conn()
        cur = conn.cursor()
        for t in batch:
            cur.execute(
                """
                INSERT INTO normative_tasks
                    (id, title, category_id, difficulty_level_id, base_hours,
                     dor, dod, risks_blockers, scale_description,
                     support_hours_monthly, sheet_name)
                VALUES (%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s)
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
                    t["id"], t["title"], t["cat_id"], t["diff_id"], t["base_hours"],
                    t["dor"], t["dod"], t["risks_blockers"], t["scale_description"],
                    t["support_hours"], t["sheet_name"],
                ),
            )

            if t["coeffs"]:
                cur.execute("DELETE FROM task_scaling_coefficients WHERE task_id = %s", (t["id"],))
                for idx, (multiplier, desc) in enumerate(t["coeffs"]):
                    cur.execute(
                        "INSERT INTO task_scaling_coefficients (task_id, multiplier, description, sort_order) "
                        "VALUES (%s, %s, %s, %s)",
                        (t["id"], multiplier, desc, idx + 1),
                    )

        conn.commit()
        cur.close()
        conn.close()

        total_tasks += len(batch)
        print(f"  [{time.strftime('%H:%M:%S')}] {matched_key}: {len(batch)} задач", flush=True)

    print(f"\n[{time.strftime('%H:%M:%S')}] Done. Total: {total_tasks} tasks.", flush=True)


if __name__ == "__main__":
    main()
