import { expect } from '@playwright/test';
import { test } from './controller.js';

test('change administrator password and sign in again', async ({ page, controller, isMobile }) => {
  await page.goto(controller.url);
  const change = page.getByRole('button', { name: 'Change password' });
  const signIn = async password => {
    await page.getByLabel('Password', { exact: true }).fill(password);
    await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  };
  await signIn(controller.password);
  await expect(change).toBeVisible();
  await expect(page.locator(isMobile ? '#chanCaps' : '#chScaleBar')).toBeAttached();
  await change.click();
  const dialog = page.getByRole('dialog', { name: 'Change administrator password' });
  const save = dialog.getByRole('button', { name: 'Save password' });
  const current = dialog.getByLabel('Current password');
  const next = controller.password + '-new';
  await current.fill('wrong');
  await dialog.getByLabel('New password', { exact: true }).fill(next);
  await dialog.getByLabel('Confirm new password').fill('mismatch');
  await save.click();
  await expect(dialog.getByRole('status')).toContainText('do not match');
  await dialog.getByLabel('Confirm new password').fill(next);
  await save.click();
  await expect(dialog.getByRole('status')).toContainText('Current password is incorrect');
  await current.fill(controller.password);
  await save.click();
  await expect(page.getByText('Password changed. Sign in with your new password.')).toBeVisible();
  await signIn(controller.password);
  await expect(page.locator('#dockerAuthError')).toContainText('Authentication failed');
  await signIn(next);
  await expect(page.locator('#dockerAuthDialog')).not.toBeVisible();
  await expect(change).toBeVisible();
  await page.close();
});
