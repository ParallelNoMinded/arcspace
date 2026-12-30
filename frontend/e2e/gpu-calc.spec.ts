import { test, expect } from '@playwright/test';

test.describe('GPU-калькулятор', () => {
  test('расчёт сайзинга для модели', async ({ page }) => {
    await page.goto('/gpu-calc');

    // Ожидаем заголовок
    await expect(page.locator('h2')).toContainText('GPU Калькулятор');

    // Выбираем модель
    await page.click('[data-testid="tab-models"]');
    await page.click('[data-testid="model-llama-3-70b"]');

    // Возвращаемся на вкладку расчёта
    await page.click('[data-testid="tab-calc"]');

    // Запускаем расчёт
    await page.click('[data-testid="calculate-button"]');

    // Ожидаем результаты
    await expect(page.locator('[data-testid="sizing-result"]')).toBeVisible();

    // Проверяем, что отображается количество GPU
    await expect(page.locator('[data-testid="total-gpus"]')).toContainText(/\d+ GPU/);
  });

  test('смета в ₽/мес', async ({ page }) => {
    await page.goto('/gpu-calc');
    await page.click('[data-testid="tab-calc"]');
    await page.click('[data-testid="calculate-button"]');

    // Ожидаем смету
    await expect(page.locator('[data-testid="estimate"]')).toBeVisible();

    // Проверяем, что отображается цена в ₽/мес
    await expect(page.locator('[data-testid="price-per-month"]')).toContainText(/₽\/мес/);

    // Проверяем, что отображается цена за 1000 запросов
    await expect(page.locator('[data-testid="price-per-1000-reqs"]')).toContainText(/₽/);
  });

  test('сравнение режимов A/B/C', async ({ page }) => {
    await page.goto('/gpu-calc');
    await page.click('[data-testid="tab-calc"]');
    await page.click('[data-testid="calculate-button"]');

    // Переключаемся на сравнение режимов
    await page.click('[data-testid="tab-modes"]');

    // Ожидаем сравнение
    await expect(page.locator('[data-testid="mode-comparison"]')).toBeVisible();

    // Проверяем, что отображаются все три режима
    await expect(page.locator('[data-testid="mode-a"]')).toBeVisible();
    await expect(page.locator('[data-testid="mode-b"]')).toBeVisible();
    await expect(page.locator('[data-testid="mode-c"]')).toBeVisible();

    // Проверяем, что отображается экономия
    await expect(page.locator('[data-testid="savings"]')).toContainText(/Экономия/);
  });

  test('экспорт сметы в CSV', async ({ page }) => {
    await page.goto('/gpu-calc');
    await page.click('[data-testid="tab-calc"]');
    await page.click('[data-testid="calculate-button"]');

    // Кликаем на "Экспорт"
    await page.click('[data-testid="export-button"]');

    // Ожидаем скачивание файла
    const download = await page.waitForEvent('download');
    expect(download.suggestedFilename()).toMatch(/\.csv$/);
  });
});