import { test, expect } from '@playwright/test';

test.describe('WBS', () => {
  test('создание задачи', async ({ page }) => {
    await page.goto('/projects/test-project/wbs');

    // Кликаем на "Добавить задачу"
    await page.click('[data-testid="add-task-button"]');

    // Ожидаем модалку создания задачи
    await expect(page.locator('[data-testid="task-dialog"]')).toBeVisible();

    // Заполняем поля
    await page.fill('[name="name"]', 'Разработать API');
    await page.fill('[name="estimatedHours"]', '16');
    await page.selectOption('[name="roleId"]', 'developer');

    // Сохраняем
    await page.click('[data-testid="save-task-button"]');

    // Ожидаем появления задачи в таблице
    await expect(page.locator('[data-testid="task-row"]').first()).toContainText('Разработать API');
  });

  test('оценка задачи', async ({ page }) => {
    await page.goto('/projects/test-project/wbs');

    // Кликаем на задачу для оценки
    await page.click('[data-testid="task-row"]').first();

    // Ожидаем поповер оценки
    await expect(page.locator('[data-testid="estimate-popover"]')).toBeVisible();

    // Меняем оценку
    await page.fill('[name="hours"]', '24');
    await page.click('[data-testid="save-estimate-button"]');

    // Ожидаем обновления оценки
    await expect(page.locator('[data-testid="task-row"]').first()).toContainText('24 ч');
  });

  test('экспорт WBS в Excel', async ({ page }) => {
    await page.goto('/projects/test-project/wbs');

    // Кликаем на "Экспорт"
    await page.click('[data-testid="export-button"]');

    // Ожидаем скачивание файла
    const download = await page.waitForEvent('download');
    expect(download.suggestedFilename()).toMatch(/\.xlsx$/);
  });
});