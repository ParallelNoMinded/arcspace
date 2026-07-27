#!/usr/bin/env python3
import os, sys, time

os.chdir(os.path.dirname(os.path.abspath(__file__)) + "/..")
sys.stdout.reconfigure(line_buffering=True)
sys.stderr.reconfigure(line_buffering=True)

print(f"[{time.strftime('%H:%M:%S')}] Starting import...", flush=True)

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from import_excel_to_supabase import main
main()
