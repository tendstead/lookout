import { test, expect, type Page } from '@playwright/test';

async function syntheticLibrary(page: Page) {
  const home = { id: 'home', name: 'Home Library', status: 'ready' };
  const shared = { id: 'shared', name: 'Shared Library', status: 'ready' };
  const servers = [home, shared];
  await page.route('**/api/v1/status', (route) =>
    route.fulfill({ json: { read_only: true } }),
  );
  await page.route('**/api/v1/servers', (route) =>
    route.fulfill({ json: { items: servers } }),
  );
  await page.route('**/api/v1/sources', (route) =>
    route.fulfill({ json: { items: [] } }),
  );
  function title(filter = '') {
    return {
      id: 'synthetic',
      name: 'Synthetic Movie',
      category: 'movie',
      year: 2026,
      provenance: 'filename',
      file_count: 2,
      files: [],
      servers: servers
        .filter(({ id }) => !filter || filter === id)
        .map(({ id, name, status }) => ({
          server_id: id,
          name,
          status: status === 'ready' ? 'available' : 'uncertain',
          files: 1,
          seasons: [],
          last_success: null,
        })),
    };
  }
  await page.route('**/api/v1/titles?*', (route) =>
    route.fulfill({
      json: {
        items: [
          title(
            new URL(route.request().url()).searchParams.get('server') ?? '',
          ),
        ],
        total: 1,
      },
    }),
  );
  await page.route('**/api/v1/titles/synthetic', (route) =>
    route.fulfill({ json: title() }),
  );
  return { home, servers };
}

test('My server opens the Library and is highlighted across copies', async ({
  page,
}, testInfo) => {
  await syntheticLibrary(page);
  await page.goto('/');
  const preference = page.getByRole('combobox', {
    name: 'My server',
    exact: true,
  });
  const filter = page.getByRole('combobox', { name: 'Servers', exact: true });
  await expect(filter).toHaveValue('');
  await preference.selectOption('home');
  await page.reload();
  await expect(filter).toHaveValue('home');
  const card = page.getByRole('link', { name: /Synthetic Movie/ });
  await expect(card).toContainText('Home Library');
  await expect(card).toContainText('My server');
  await expect(card).not.toContainText('Shared Library');
  await filter.selectOption('shared');
  await expect(card).toContainText('Shared Library');
  await expect(card).not.toContainText('My server');
  await filter.selectOption('');
  await expect(preference).toHaveValue('home');
  await expect(card.locator('.server-badge')).toHaveCount(2);
  await expect(card.locator('.my-server')).toContainText('Home Library');
  await card.click();
  const home = page.getByRole('article').filter({ hasText: 'Home Library' });
  const shared = page
    .getByRole('article')
    .filter({ hasText: 'Shared Library' });
  await expect(home).toContainText('My server');
  await expect(home).toContainText('Available');
  await expect(shared).toContainText('Available');
  await expect(shared).not.toContainText('My server');

  if (testInfo.project.name === 'mobile') {
    await home.evaluate((element) =>
      element.scrollIntoView({ block: 'center' }),
    );
    await expect(home).toBeInViewport();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
    const path =
      process.env.UPDATE_SCREENSHOTS === '1'
        ? '../docs/screenshots/my-server.png'
        : testInfo.outputPath('my-server.png');
    await page.screenshot({ path });
    await testInfo.attach('My server on mobile', {
      path,
      contentType: 'image/png',
    });
  }
});

test('My server can be changed and cleared', async ({ page }) => {
  await syntheticLibrary(page);
  await page.goto('/');
  const preference = page.getByRole('combobox', {
    name: 'My server',
    exact: true,
  });
  const filter = page.getByRole('combobox', { name: 'Servers', exact: true });
  await preference.selectOption('home');
  await preference.selectOption('shared');
  await page.reload();
  await expect(filter).toHaveValue('shared');
  await preference.selectOption('');
  await page.reload();
  await expect(filter).toHaveValue('');
  await expect(preference).toHaveValue('');
});

test('a configured offline server remains selected until it is removed', async ({
  page,
}) => {
  const { home, servers } = await syntheticLibrary(page);
  await page.goto('/');
  const preference = page.getByRole('combobox', {
    name: 'My server',
    exact: true,
  });
  const filter = page.getByRole('combobox', { name: 'Servers', exact: true });
  await preference.selectOption('home');

  home.status = 'error';
  await page.reload();
  await expect(filter).toHaveValue('home');
  const badge = page
    .locator('.server-badge')
    .filter({ hasText: 'Home Library' });
  await expect(badge).toContainText('My server');
  await expect(badge).toHaveAttribute('title', 'Uncertain / needs checking');

  home.name = 'Renamed Library';
  home.status = 'stale';
  await page.reload();
  await expect(filter).toHaveValue('home');
  await expect(preference).toHaveValue('home');
  const renamed = page.locator('.server-badge').filter({ hasText: home.name });
  await expect(renamed).toContainText('My server');
  await expect(renamed).toHaveAttribute('title', 'Uncertain / needs checking');

  servers.shift();
  await page.reload();
  await expect(filter).toHaveValue('');
  await expect(preference).toHaveValue('');
  await expect(
    page.getByRole('link', { name: /Synthetic Movie/ }),
  ).toContainText('Shared Library');
});
