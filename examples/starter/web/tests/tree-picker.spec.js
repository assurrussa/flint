import { expect, test } from '@playwright/test';
import { signInDirectory } from './support.js';

test.describe('P3.1 TreePicker', () => {
  test('navigates BelongsTo categories and BelongsToMany LeafOnly departments with keyboard and search', async ({ page }) => {
    await signInDirectory(page);
    await page.setViewportSize({ width: 320, height: 740 });

    // 1. Self-referential BelongsTo: Categories
    await page.goto('/panel/tree-categories/4/edit');
    const trigger = page.locator('[data-tree-picker="field-parent"] .flint-tree-picker-trigger');
    await trigger.click();

    const tree = page.getByRole('tree', { name: 'Parent category' });
    await expect(tree).toBeVisible();
    await expect(tree.locator('[data-tree-id="1"]')).toContainText('Electronics');
    await page.getByPlaceholder('Search tree').press('Escape');
    await expect(trigger).toBeFocused();
    await trigger.click();
    await expect(tree.locator('[data-tree-toggle="1"]')).toHaveCSS('width', '44px');
    // Hidden category #5 must never appear when expanding Electronics (#1).
    await tree.locator('[data-tree-toggle="1"]').click();
    await expect(tree.locator('[data-tree-id="2"]')).toContainText('Computers');
    await expect(tree.locator('[data-tree-id="5"]')).toHaveCount(0);

    // Search finds deep leaf with ancestor path.
    const search = page.getByPlaceholder('Search tree');
    await search.fill('Laptop');
    await expect(tree.locator('[data-tree-id="3"]')).toContainText('Electronics / Computers');
    await tree.locator('[data-tree-id="3"]').click();
    await expect(page.locator('[data-tree-chip="3"]')).toContainText('Laptops');
    await expect(trigger).toBeFocused();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);

    await Promise.all([
      page.waitForURL(/\/panel\/tree-categories(?:\?.*)?$/),
      page.locator('[data-flint-save]').click(),
    ]);
    await page.goto('/panel/tree-categories/4/edit');
    await expect(page.locator('[data-tree-chip="3"]')).toContainText('Laptops');

    // 2. Scoped BelongsToMany with TreeLeafOnly: Departments
    await page.goto('/panel/tree-teams/1/edit');
    await page.locator('[data-tree-picker="field-departments"] .flint-tree-picker-trigger').click();
    const deptTree = page.getByRole('tree', { name: 'Departments' });
    await expect(deptTree.locator('[data-tree-id="2"]')).toContainText('Engineering');
    // Holding (#1) is outside scope and must never appear.
    await expect(deptTree.locator('[data-tree-id="1"]')).toHaveCount(0);
    // Engineering is non-selectable branch (LeafOnly), clicking its toggle expands leaves.
    await expect(deptTree.locator('[data-tree-id="2"]')).toHaveAttribute('data-selectable', 'false');
    await deptTree.locator('[data-tree-toggle="2"]').click();
    await expect(deptTree.locator('[data-tree-id="3"]')).toContainText('Backend');
    await expect(deptTree.locator('[data-tree-id="4"]')).toContainText('Frontend');

    // Select Backend (#3) -> parent Engineering (#2) shows visual indeterminate check.
    await deptTree.locator('[data-tree-id="3"]').click();
    await expect(deptTree.locator('[data-tree-id="2"] .flint-tree-check')).toHaveAttribute('data-state', 'indeterminate');
    await expect(page.locator('[data-tree-chip="3"]')).toContainText('Backend');

    await Promise.all([
      page.waitForURL(/\/panel\/tree-teams(?:\?.*)?$/),
      page.locator('[data-flint-save]').click(),
    ]);
    await page.goto('/panel/tree-teams/1/edit');
    await expect(page.locator('[data-tree-chip="3"]')).toContainText('Backend');
    await expect(page.locator('[data-tree-chip="4"]')).toHaveCount(0);
  });
});
