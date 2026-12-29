package gpucalc

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
)

// ExportEstimateToCSV экспортирует смету в CSV файл.
// estimates — список смет для экспорта.
// filename — имя файла для сохранения.
func ExportEstimateToCSV(estimates []Estimate, filename string) error {
	file, err := os.Create(filename)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	// Заголовок
	header := []string{
		"Модель",
		"Конфигурация",
		"Провайдер",
		"Платформа",
		"Реплики",
		"Всего GPU",
		"Цена ₽/мес",
		"Цена ₽/1000 запросов",
		"Запросов в месяц",
		"Валюта",
	}
	if err := writer.Write(header); err != nil {
		return fmt.Errorf("write header: %w", err)
	}

	// Данные
	for _, est := range estimates {
		row := []string{
			est.ModelName,
			est.Configuration,
			est.Provider,
			est.Platform,
			strconv.Itoa(est.Replicas),
			strconv.Itoa(est.TotalGPUs),
			fmt.Sprintf("%.2f", est.PricePerMonth),
			fmt.Sprintf("%.2f", est.PricePer1000Reqs),
			strconv.FormatInt(est.RequestsPerMonth, 10),
			est.Currency,
		}
		if err := writer.Write(row); err != nil {
			return fmt.Errorf("write row: %w", err)
		}
	}

	return nil
}

// ExportModeComparisonToCSV экспортирует сравнение режимов в CSV файл.
// result — результат сравнения режимов.
// filename — имя файла для сохранения.
func ExportModeComparisonToCSV(result ModeComparisonResult, filename string) error {
	file, err := os.Create(filename)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	// Заголовок
	header := []string{
		"Модель",
		"Режим",
		"Название режима",
		"Реплики",
		"Всего GPU",
		"Цена ₽/мес",
		"Цена ₽/1000 запросов",
		"Throughput RPS",
		"Эффективность",
	}
	if err := writer.Write(header); err != nil {
		return fmt.Errorf("write header: %w", err)
	}

	// Данные
	for _, mode := range result.ComparisonModes {
		row := []string{
			result.ModelName,
			string(mode.Mode),
			mode.ModeName,
			strconv.Itoa(mode.Replicas),
			strconv.Itoa(mode.TotalGPUs),
			fmt.Sprintf("%.2f", mode.PricePerMonth),
			fmt.Sprintf("%.2f", mode.PricePer1000Reqs),
			fmt.Sprintf("%.2f", mode.ThroughputRPS),
			fmt.Sprintf("%.1f", mode.Efficiency),
		}
		if err := writer.Write(row); err != nil {
			return fmt.Errorf("write row: %w", err)
		}
	}

	// Итоговая строка с лучшей экономией
	summaryRow := []string{
		result.ModelName,
		"ИТОГ",
		fmt.Sprintf("Лучший режим: %s", getModeName(result.BestMode)),
		"",
		"",
		fmt.Sprintf("%.2f", result.SavingsRub),
		fmt.Sprintf("%.1f%%", result.SavingsPercent),
		"",
		"",
	}
	if err := writer.Write(summaryRow); err != nil {
		return fmt.Errorf("write summary: %w", err)
	}

	return nil
}

// ExportSensitivityToCSV экспортирует анализ чувствительности в CSV файл.
// analysis — анализ чувствительности.
// filename — имя файла для сохранения.
func ExportSensitivityToCSV(analysis SensitivityAnalysis, filename string) error {
	file, err := os.Create(filename)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	// Заголовок
	header := []string{
		"Сценарий",
		"Множитель",
		"Требуемый RPS",
		"Фактический RPS",
		"Реплик нужно",
		"Выполнимо",
		"Цена ₽/мес",
	}
	if err := writer.Write(header); err != nil {
		return fmt.Errorf("write header: %w", err)
	}

	// Данные
	for _, scenario := range analysis.Scenarios {
		feasible := "Да"
		if !scenario.Feasible {
			feasible = "Нет"
		}
		row := []string{
			scenario.Name,
			fmt.Sprintf("%.2f", scenario.Multiplier),
			fmt.Sprintf("%.2f", scenario.RequiredRPS),
			fmt.Sprintf("%.2f", scenario.ActualRPS),
			strconv.Itoa(scenario.ReplicasNeeded),
			feasible,
			fmt.Sprintf("%.2f", scenario.PricePerMonth),
		}
		if err := writer.Write(row); err != nil {
			return fmt.Errorf("write row: %w", err)
		}
	}

	// Итоговая строка
	summaryRow := []string{
		"МАКС",
		"",
		"",
		fmt.Sprintf("%.2f", analysis.MaxLoadRPS),
		"",
		"",
		"",
	}
	if err := writer.Write(summaryRow); err != nil {
		return fmt.Errorf("write summary: %w", err)
	}

	return nil
}