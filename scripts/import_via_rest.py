#!/usr/bin/env python3
"""
Import Excel into Supabase via REST API (supabase-py).
Bypasses PgBouncer pooler issues.
"""
import os, sys, time, json, re
import openpyxl
from supabase import create_client, Client

os.chdir(os.path.dirname(os.path.abspath(__file__)) + "/..")
sys.stdout.reconfigure(line_buffering=True)
sys.stderr.reconfigure(line_buffering=True)

EXCEL_PATH = "Таблица трудозатрат.xlsx"

SUPABASE_URL = "https://pzjnqwyeqjugbmvacpok.supabase.co"
SUPABASE_ANON_KEY = "sb_publishable_hkjHRQ-U08QwnOXsSqjZbQ_sg3980Ma"
SUPABASE_SERVICE_KEY = "sb_secret_8Ehv7bLGOIxndGXF7L8thg_TW8AMHGk"


def parse_scaling_coefficients(raw):
    if not raw or not isinstance(raw, str):
        return []
    raw = raw.strip()
    if not raw:
        return []
    results = []
    for part in re.split(r";\s*", raw):
        part = part.strip()
        m = re.match(r"x([\d.]+)\s*(.*)", part)
        if m:
            results.append({"multiplier": float(m.group(1)), "description": m.group(2).strip()})
    return results


def parse_hours(value):
    if value is None:
        return 0.0
    if isinstance(value, (int, float)):
        return float(value)
    try:
        return float(str(value).strip().replace(",", "."))
    except ValueError:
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

    sb: Client = create_client(SUPABASE_URL, SUPABASE_SERVICE_KEY)
    print("  Supabase client ready", flush=True)

    # --- 1. Ensure difficulty levels ---
    print(f"[{time.strftime('%H:%M:%S')}] Ensuring difficulty levels...", flush=True)
    diff_map = {}
    for name, order in [("Базовый", 1), ("С опциями", 2), ("Продвинутый", 3)]:
        existing = sb.table("difficulty_levels").select("id").eq("name", name).execute()
        if existing.data and len(existing.data) > 0:
            diff_map[name] = existing.data[0]["id"]
        else:
            res = sb.table("difficulty_levels").insert({"name": name, "sort_order": order}).execute()
            diff_map[name] = res.data[0]["id"]
    print(f"  Difficulty levels: {list(diff_map.keys())}", flush=True)

    # --- 2. Clear existing data (tasks first, then categories) ---
    print(f"[{time.strftime('%H:%M:%S')}] Clearing existing data...", flush=True)
    existing = sb.table("normative_tasks").select("id").execute()
    if existing.data:
        ids = [t["id"] for t in existing.data]
        for i in range(0, len(ids), 30):
            chunk = ids[i:i+30]
            sb.table("task_scaling_coefficients").delete().in_("task_id", chunk).execute()
            sb.table("task_dod_items").delete().in_("task_id", chunk).execute()
            sb.table("task_dor_items").delete().in_("task_id", chunk).execute()
            sb.table("normative_tasks").delete().in_("id", chunk).execute()
    print(f"  Cleared {len(existing.data) if existing.data else 0} old tasks.", flush=True)
    # Clear all categories (no FK constraints after tasks are gone)
    existing_cats = sb.table("categories").select("id").execute()
    if existing_cats.data:
        for cat in existing_cats.data:
            sb.table("categories").delete().eq("id", cat["id"]).execute()
    print(f"  Cleared {len(existing_cats.data) if existing_cats.data else 0} old categories.", flush=True)

    # --- 3. Insert categories from sheet names ---
    print(f"[{time.strftime('%H:%M:%S')}] Inserting categories from sheets...", flush=True)
    sheet_names = list(wb.sheetnames)
    cat_map = {}
    for cat_name in sheet_names:
        res = sb.table("categories").insert({"name": cat_name}).execute()
        cat_map[cat_name] = res.data[0]["id"]
    print(f"  Categories: {len(cat_map)}", flush=True)

    # --- 4. Import tasks ---
    total = 0
    for sheet_name in sheet_names:
        cat_id = cat_map.get(sheet_name)
        if not cat_id:
            continue

        ws = wb[sheet_name]
        rows_batch = []
        for row in ws.iter_rows(min_row=2, values_only=True):
            task_id = row[0]
            if task_id is None:
                continue
            task_id = str(task_id).strip()
            if not task_id:
                continue
            title = str(row[3]) if row[3] else ""
            if not title:
                continue

            diff_name = parse_difficulty(row[2])
            diff_id = diff_map[diff_name]
            k_raw = str(row[10]) if row[10] else None
            coeffs = parse_scaling_coefficients(k_raw)

            rows_batch.append({
                "id": task_id,
                "title": title,
                "category_id": cat_id,
                "difficulty_level_id": diff_id,
                "base_hours": parse_hours(row[4]),
                "dor": str(row[5]) if row[5] else "",
                "dod": str(row[6]) if row[6] else "",
                "risks_blockers": str(row[7]) if row[7] else "",
                "scale_description": str(row[8]) if row[8] else "",
                "support_hours_monthly": parse_hours(row[9]),
                "sheet_name": sheet_name,
                "coeffs": coeffs,
            })

        if not rows_batch:
            continue

        # Upsert via REST API
        for t in rows_batch:
            coeffs = t.pop("coeffs")
            try:
                existing = sb.table("normative_tasks").select("id").eq("id", t["id"]).execute()
                if existing.data and len(existing.data) > 0:
                    sb.table("normative_tasks").update(t).eq("id", t["id"]).execute()
                else:
                    sb.table("normative_tasks").insert(t).execute()

                if coeffs:
                    sb.table("task_scaling_coefficients").delete().eq("task_id", t["id"]).execute()
                    for idx, c in enumerate(coeffs):
                        sb.table("task_scaling_coefficients").insert({
                            "task_id": t["id"],
                            "multiplier": c["multiplier"],
                            "description": c["description"],
                            "sort_order": idx + 1,
                        }).execute()

                # Parse DoR and DoD into individual items
                dor_text = t.get("dor", "")
                dod_text = t.get("dod", "")
                if dor_text:
                    sb.table("task_dor_items").delete().eq("task_id", t["id"]).execute()
                    for idx, line in enumerate(dor_text.replace("\r\n", "\n").split("\n")):
                        line = line.strip().lstrip("-•*▶▸").strip()
                        if line:
                            sb.table("task_dor_items").insert({
                                "task_id": t["id"],
                                "item_number": idx + 1,
                                "description": line,
                            }).execute()
                if dod_text:
                    sb.table("task_dod_items").delete().eq("task_id", t["id"]).execute()
                    for idx, line in enumerate(dod_text.replace("\r\n", "\n").split("\n")):
                        line = line.strip().lstrip("-•*▶▸").strip()
                        if line:
                            sb.table("task_dod_items").insert({
                                "task_id": t["id"],
                                "item_number": idx + 1,
                                "description": line,
                            }).execute()
            except Exception as e:
                print(f"  ERROR {t['id']}: {e}", flush=True)

            t["coeffs"] = coeffs

        total += len(rows_batch)
        print(f"  [{time.strftime('%H:%M:%S')}] {sheet_name}: {len(rows_batch)} tasks", flush=True)

    print(f"\n[{time.strftime('%H:%M:%S')}] Done. Total: {total} tasks.", flush=True)


if __name__ == "__main__":
    main()
