import { test, expect } from '@playwright/test';

test.describe('Анализ PRD', () => {
  test('загрузка PRD и запуск анализа', async ({ page }) => {
    // Переход на главную страницу
    await page.goto('/');

    // Ожидаем landing page
    await expect(page.locator('h1')).toContainText('ArcSpace');

    // Кликаем на "Начать анализ" или аналогичную кнопку
    // (селектор зависит от реальной разметки)
    await page.click('[data-testid="start-analysis"]');

    // Ожидаем форму загрузки PRD
    await expect(page.locator('[data-testid="prd-upload"]')).toBeVisible();

    // Загружаем тестовый PRD
    const fileInput = page.locator('input[type="file"]');
    await fileInput.setInputFiles('e2e/fixtures/test-prd.md');

    // Запускаем анализ
    await page.click('[data-testid="analyze-button"]');

    // Ожидаем прогресс анализа
    await expect(page.locator('[data-testid="analysis-progress"]')).toBeVisible();

    // Ожидаем завершения анализа (таймаут 5 минут)
    await expect(page.locator('[data-testid="analysis-complete"]')).toBeVisible({ timeout: 300000 });
  });

  test('отмена анализа', async ({ page }) => {
    await page.goto('/');
    await page.click('[data-testid="start-analysis"]');

    const fileInput = page.locator('input[type="file"]');
    await fileInput.setInputFiles('e2e/fixtures/test-prd.md');
    await page.click('[data-testid="analyze-button"]');

    // Отменяем анализ
    await page.click('[data-testid="cancel-button"]');

    // Ожидаем возврата на главную
    await expect(page.locator('h1')).toContainText('ArcSpace');
  });
});