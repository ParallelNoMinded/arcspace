import { test, expect } from '@playwright/test';

test.describe('Архитектура', () => {
  test('просмотр диаграмм C1-C4', async ({ page }) => {
    // Логин и переход к проекту
    await page.goto('/login');
    await page.fill('[name="email"]', 'test@example.com');
    await page.fill('[name="password"]', 'password');
    await page.click('[type="submit"]');

    await page.goto('/projects/test-project');

    // Проверяем вкладку C1 (Context)
    await page.click('[data-testid="tab-c1"]');
    await expect(page.locator('[data-testid="diagram-c1"]')).toBeVisible();

    // Проверяем вкладку C2 (Containers)
    await page.click('[data-testid="tab-c2"]');
    await expect(page.locator('[data-testid="diagram-c2"]')).toBeVisible();

    // Проверяем вкладку C3 (Components)
    await page.click('[data-testid="tab-c3"]');
    await expect(page.locator('[data-testid="diagram-c3"]')).toBeVisible();

    // Проверяем вкладку Deploy
    await page.click('[data-testid="tab-deploy"]');
    await expect(page.locator('[data-testid="diagram-deploy"]')).toBeVisible();
  });

  test('редактирование диаграммы', async ({ page }) => {
    await page.goto('/projects/test-project');
    await page.click('[data-testid="tab-c2"]');

    // Кликаем на элемент для редактирования
    await page.click('[data-testid="element-api-gateway"]');

    // Ожидаем модалку редактирования
    await expect(page.locator('[data-testid="edit-modal"]')).toBeVisible();

    // Изменяем название
    await page.fill('[name="label"]', 'API Gateway v2');
    await page.click('[data-testid="save-button"]');

    // Ожидаем сохранения
    await expect(page.locator('[data-testid="element-api-gateway"]')).toContainText('API Gateway v2');
  });
});