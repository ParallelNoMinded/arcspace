#!/usr/bin/env python3
import os, openpyxl
os.chdir(os.path.dirname(os.path.abspath(__file__)) + "/..")
wb = openpyxl.load_workbook("Таблица трудозатрат.xlsx", data_only=True)
for n in wb.sheetnames:
    print(f'    "{n}",')
