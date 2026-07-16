#!/usr/bin/env python3
import openpyxl
wb = openpyxl.load_workbook("Таблица трудозатрат.xlsx", data_only=True)
for n in wb.sheetnames:
    print(n)
