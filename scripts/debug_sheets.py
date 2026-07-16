#!/usr/bin/env python3
import openpyxl
wb = openpyxl.load_workbook("Таблица трудозатрат.xlsx", data_only=True)
for n in wb.sheetnames:
    print(repr(n))
print("---")
# Compare with expected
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
for e in expected:
    if e not in wb.sheetnames:
        print(f"MISSING from sheets: {e!r}")
