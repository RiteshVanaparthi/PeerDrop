import { expect, test } from '@playwright/test';

test.describe('PeerDrop foundation shell', () => {
  test('loads, reports real signaling health and exposes the security model', async ({ page }) => {
    await page.goto('/');

    await expect(page).toHaveTitle(/PeerDrop/);
    await expect(
      page.getByRole('heading', { level: 1, name: /Send files device to device/i }),
    ).toBeVisible();

    // The E2E stack runs the real Go health endpoint behind the Vite dev proxy.
    await expect(page.getByLabel('Signaling online health check')).toBeVisible();

    const readiness = page.getByRole('list', { name: 'Detected browser capabilities' });
    await expect(readiness).toBeVisible();
    await expect(readiness.getByRole('listitem')).toHaveCount(7);
    await expect(page.getByText('Foundation preview', { exact: true })).toBeVisible();

    await page.getByRole('button', { name: 'Security model' }).click();
    const dialog = page.getByRole('dialog', { name: /The trust model, plainly stated/i });
    await expect(dialog).toBeVisible();
    await expect(dialog).toContainText('What the server can see');
    await expect(dialog).toContainText('The caveat that matters');

    await page.keyboard.press('Escape');
    await expect(dialog).toBeHidden();
  });
});
