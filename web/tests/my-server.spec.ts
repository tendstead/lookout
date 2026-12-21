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

test('Wanted keeps the original destination after changing My server', async ({
  page,
}, testInfo) => {
  await syntheticLibrary(page);
  let readOnly = false;
  await page.route('**/api/v1/status', (r) =>
    r.fulfill({ json: { read_only: readOnly } }),
  );
  await page.route('**/api/v1/titles/synthetic', (r) =>
    r.fulfill({
      json: {
        id: 'synthetic',
        name: 'Synthetic Movie',
        category: 'movie',
        year: 2026,
        provider_ids: { imdb: 'tt1' },
        file_count: 1,
        files: [],
        servers: [
          {
            server_id: 'shared',
            name: 'Shared Library',
            status: 'available',
            files: 1,
            seasons: [],
          },
        ],
      },
    }),
  );
  let saved: Record<string, unknown> | undefined;
  await page.route('**/api/v1/wanted', (r) => {
    if (r.request().method() === 'POST') saved = r.request().postDataJSON();
    return r.fulfill({
      json: {
        items: [
          {
            ...saved,
            id: 'one',
            status: 'missing',
            servers: [
              {
                server_id: 'home',
                name: 'Home Library',
                status: 'missing',
                content: [],
              },
              {
                server_id: 'shared',
                name: 'Shared Library',
                status: 'available',
                content: ['Movie'],
              },
            ],
          },
        ],
      },
    });
  });
  await page.goto('/');
  const preference = page.getByRole('combobox', {
    name: 'My server',
    exact: true,
  });
  await preference.selectOption('home');
  await page.goto('/titles/synthetic');
  const action = page.getByRole('button', { name: /Want on my server/ });
  await action.click();
  await expect(page.getByText('Added to Wanted')).toBeVisible();
  expect(saved).toMatchObject({
    destination_server_id: 'home',
    provider_ids: { imdb: 'tt1' },
  });
  await page.goto('/');
  await preference.selectOption('shared');
  await page.goto('/wanted');
  const card = page.locator('.wanted-card');
  await expect(card).toContainText('Destination: Home Library');
  await expect(card.locator('.wanted-server').first()).toContainText(
    'Not found',
  );
  await expect(card.locator('.wanted-server').last()).toContainText(
    'Available',
  );
  if (testInfo.project.name === 'mobile') {
    await card.evaluate((el) => el.scrollIntoView({ block: 'center' }));
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
    const path =
      process.env.UPDATE_SCREENSHOTS === '1'
        ? '../docs/screenshots/wanted-destination.png'
        : testInfo.outputPath('wanted-destination.png');
    await page.screenshot({ path });
    await testInfo.attach('Wanted destination', {
      path,
      contentType: 'image/png',
    });
  }
  await page.goto('/');
  await preference.selectOption('home');
  readOnly = true;
  await page.goto('/titles/synthetic');
  await expect(
    page.getByRole('heading', { name: 'Synthetic Movie' }),
  ).toBeVisible();
  await expect(action).toHaveCount(0);
});
