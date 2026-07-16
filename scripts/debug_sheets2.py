#!/usr/bin/env python3
import openpyxl
wb = openpyxl.load_workbook("Таблица трудозатрат.xlsx", data_only=True)
actual = list(wb.sheetnames)

# copy the exact strings from the import script
expected = [
    "DevOps Kubernetes Cloud", "DevOps Kubernetes On-premise", "DevOps Сборка образов",
    "DevOps Security", "DevOps Monitoring", "DevOps Backup", "DevOps CICD",
    "DevOps Платформа как сервис", "DevOps Network", "DevOps LLM Inference", "DevOps Keycloack",
    "Backend SSO и аутентификация", "Backend Kafka", "Backend Rabbit", "Backend PostgreSQL",
    "Backend Langgraph", "Backend Managed RAG", "Backend on-prem RAG",
    "Backend Telephony Yandex Agents", "Backend Telephony Self-hosted",
    "Backend Bitrix", "Backend Max", "Backend Telegram", "Backend 1C",
    "Backend ETL", "Backend OpenWebUI", "Backend MCP", "Backend Web Parsing",
    "DS OCR", "DS Doc Parsing", "DS Промптинг", "DS Agents", "QA"
]

for a, e in zip(actual, expected):
    if a != e:
        print(f"DIFF:\n  actual:   {a!r} ({a.encode('utf-8')!r})\n  expected: {e!r} ({e.encode('utf-8')!r})\n")
