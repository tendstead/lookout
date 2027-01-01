<script lang="ts">
  import { onMount } from 'svelte';
  import { AppShell, type Destination } from '@tendstead/ui';
  import { translate, storedLocale, type Locale, type Key } from './lib/i18n';
  import Icon from './lib/Icon.svelte';
  import LibraryIcon from './lib/LibraryIcon.svelte';
  import SystemIcon from './lib/SystemIcon.svelte';
  import Library from './lib/Library.svelte';
  import FileDifferences from './lib/FileDifferences.svelte';
  import Connections from './lib/Connections.svelte';
  import Releases from './lib/Releases.svelte';
  import Servers from './lib/Servers.svelte';
  import Wanted from './lib/Wanted.svelte';
  import Transfers from './lib/Transfers.svelte';
  let locale = $state<Locale>('en');
  let dark = $state(false);
  let limitWidth = $state(false);
  let showFlags = $state(false);
  let pathname = $state(window.location.pathname);
  let checking = $state(true);
  let readOnly = $state(true);
  let transfersEnabled = $state(false);
  let service = $state<boolean | null>(null);
  let database = $state<boolean | null>(null);
  let checked = $state<Date | null>(null);
  const t = (key: Key) => translate(locale, key);
  const destinations = $derived<Destination[]>([
    { id: 'overview', label: t('overview'), href: '/', icon: LibraryIcon },
    {
      id: 'releases',
      label: t('releases'),
      href: '/releases',
      icon: SystemIcon,
    },
    { id: 'wanted', label: t('wanted'), href: '/wanted', icon: LibraryIcon },
    {
      id: 'file-differences',
      label: t('fileDifferences'),
      href: '/file-differences',
      icon: LibraryIcon,
    },
    ...(transfersEnabled
      ? [
          {
            id: 'transfers',
            label: t('transfers'),
            href: '/transfers',
            icon: SystemIcon,
          },
        ]
      : []),
    { id: 'servers', label: t('servers'), href: '/servers', icon: SystemIcon },
    { id: 'sources', label: t('sources'), href: '/sources', icon: SystemIcon },
    {
      id: 'connections',
      label: t('connections'),
      href: '/connections',
      icon: SystemIcon,
    },
    { id: 'system', label: t('system'), href: '/system', icon: SystemIcon },
  ]);
  const isFileDifferences = $derived(pathname === '/file-differences');
  const isTransfers = $derived(pathname === '/transfers');
  const isWanted = $derived(pathname === '/wanted');
  const isServers = $derived(pathname === '/servers');
  const isSystem = $derived(pathname === '/system');
  const isSources = $derived(pathname === '/sources');
  const isConnections = $derived(pathname === '/connections');
  const isReleases = $derived(pathname === '/releases');
  const isDetail = $derived(pathname.startsWith('/titles/'));
  const isGallery = $derived(isReleases || pathname === '/');
  function toggleWidth() {
    limitWidth = !limitWidth;
    save('lookout.limitWidth', String(limitWidth));
  }
  function save(key: string, value: string) {
    try {
      localStorage.setItem(key, value);
    } catch {
      /* preferences remain usable when storage is unavailable */
    }
  }
  function changeLocale(value: Locale) {
    locale = value;
    save('lookout.locale', value);
  }
  function toggleTheme() {
    dark = !dark;
    save('lookout.theme', dark ? 'dark' : 'light');
  }
  $effect(() => {
    document.documentElement.lang = locale;
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    document.title = `${isTransfers ? t('transfers') : isFileDifferences ? t('fileDifferences') : isSystem ? t('system') : isConnections ? t('connections') : t('overview')} · Lookout`;
  });
  async function check() {
    checking = true;
    const probe = async (path: string) => {
      try {
        const response = await fetch(path, {
          cache: 'no-store',
          signal: AbortSignal.timeout(4000),
        });
        return response.ok;
      } catch {
        return false;
      }
    };
    [service, database] = await Promise.all([
      probe('/healthz'),
      probe('/readyz'),
    ]);
    checked = new Date();
    checking = false;
  }
  async function loadMode() {
    try {
      const response = await fetch('/api/v1/status', {
        cache: 'no-store',
        signal: AbortSignal.timeout(4000),
      });
      if (response.ok) {
        const mode = await response.json();
        readOnly = mode.read_only !== false;
        transfersEnabled = mode.transfers_enabled === true;
      }
    } catch {
      // Keep the UI read-only if the deployment mode is unavailable.
    }
  }
  onMount(() => {
    try {
      locale = storedLocale(localStorage.getItem('lookout.locale'));
      dark = localStorage.getItem('lookout.theme') === 'dark';
      limitWidth = localStorage.getItem('lookout.limitWidth') === 'true';
      showFlags = localStorage.getItem('lookout.showLanguageFlags') === 'true';
    } catch {
      /* use defaults */
    }
    void check();
    void loadMode();
    const pop = () => {
      pathname = window.location.pathname;
    };
    window.addEventListener('popstate', pop);
    return () => window.removeEventListener('popstate', pop);
  });
  function navigate(event: MouseEvent, destination: Destination) {
    event.preventDefault();
    history.pushState({}, '', destination.href);
    pathname = destination.href;
    window.scrollTo(0, 0);
  }
</script>

<AppShell
  brand="Tendstead"
  appLabel="Lookout"
  pageTitle={isTransfers
    ? t('transfers')
    : isFileDifferences
      ? t('fileDifferences')
      : isWanted
        ? t('wanted')
        : isServers
          ? t('servers')
          : isReleases
            ? t('releases')
            : isConnections
              ? t('connections')
              : isSystem
                ? t('system')
                : isSources
                  ? t('sources')
                  : isDetail
                    ? t('library')
                    : t('overview')}
  {pathname}
  {destinations}
  mobilePrimaryIds={['overview', 'releases', 'sources']}
  onNavigate={navigate}
  {locale}
>
  {#snippet pageActions()}
    <div class="preferences">
      {#if isGallery}<button
          class="width-button"
          aria-label={t('limitWidth')}
          aria-pressed={limitWidth}
          title={t('limitWidthHint')}
          onclick={toggleWidth}
        >
          <Icon kind="library" size={18} /><span>{t('limitWidth')}</span>
        </button>{/if}
      <div class="language" role="group" aria-label={t('language')}>
        <button
          class={{ active: locale === 'en' }}
          aria-pressed={locale === 'en'}
          onclick={() => changeLocale('en')}
        >
          EN
        </button><button
          class={{ active: locale === 'de' }}
          aria-pressed={locale === 'de'}
          onclick={() => changeLocale('de')}
        >
          DE
        </button>
      </div>
      <button
        class="icon-button"
        aria-label={dark ? t('themeLight') : t('themeDark')}
        onclick={toggleTheme}
      >
        <Icon kind={dark ? 'sun' : 'moon'} size={19} />
      </button>
    </div>
  {/snippet}
  <div
    class={[
      'page',
      {
        'gallery-page': isGallery,
        'overview-page': pathname === '/',
        'width-limited': isGallery && limitWidth,
      },
    ]}
  >
    {#if !isSystem}
      {#if !isWanted && !isServers && !isSources && !isDetail && !isConnections && !isReleases && !isFileDifferences && !isTransfers}<section
          class="intro"
        >
          <p class="eyebrow">{t('local')}</p>
          <h2>{t('headline')}</h2>
          <p class="lead">{t('intro')}</p>
        </section>{/if}
      {#if isTransfers}<Transfers
          {locale}
          enabled={transfersEnabled}
        />{:else if isFileDifferences}<FileDifferences
          {locale}
          {showFlags}
        />{:else if isWanted}<Wanted
          {locale}
          {readOnly}
        />{:else if isServers}<Servers
          {locale}
          {readOnly}
        />{:else if isReleases}<Releases
          {locale}
          {readOnly}
        />{:else if isConnections}<Connections
          {locale}
          {readOnly}
        />{:else}{#key pathname}<Library
            {locale}
            {readOnly}
            {showFlags}
            mode={isSources ? 'sources' : isDetail ? 'detail' : 'overview'}
            titleID={isDetail ? pathname.slice('/titles/'.length) : ''}
          />{/key}{/if}
    {:else}
      <section class="intro">
        <p class="eyebrow">Lookout</p>
        <h2>{t('status')}</h2>
        <p class="lead">{t('systemIntro')}</p>
      </section>
    {/if}
    <section class="status-card" aria-labelledby="status-title">
      <div class="section-heading">
        <h3 id="status-title">{t('status')}</h3>
        <button
          class="text-button"
          disabled={checking}
          onclick={() => void check()}
        >
          <Icon kind="refresh" size={16} />{checking
            ? t('checkingButton')
            : t('refresh')}
        </button>
      </div>
      <div class="status-grid" aria-live="polite">
        <div class="status-item">
          <span>{t('service')}</span><strong
            class={{ unavailable: service === false }}
          >
            <i class={{ off: service === false }}></i>{service === null
              ? t('checking')
              : service
                ? t('available')
                : t('unavailable')}
          </strong>
        </div>
        <div class="status-item">
          <span>{t('database')}</span><strong
            data-testid="database-status"
            class={{ unavailable: database === false }}
          >
            <i class={{ off: database === false }}></i>{database === null
              ? t('checking')
              : database
                ? t('connected')
                : t('unavailable')}
          </strong>
        </div>
      </div>
      <p class="checked">
        {t('lastChecked')}: {checked
          ? new Intl.DateTimeFormat(locale, {
              hour: '2-digit',
              minute: '2-digit',
              second: '2-digit',
            }).format(checked)
          : t('notChecked')}
      </p>
    </section>
    {#if isSystem}
      <section class="details-card">
        <h3>{t('preferences')}</h3>
        <p>
          <label class="flag-setting">
            <input
              type="checkbox"
              checked={showFlags}
              onchange={(event) => {
                showFlags = event.currentTarget.checked;
                save('lookout.showLanguageFlags', String(showFlags));
              }}
            />
            {t('showLanguageFlags')}
          </label>
        </p>
      </section>
      <section class="details-card">
        <h3>{t('architecture')}</h3>
        <p>{t('architectureText')}</p>
        <dl>
          <div>
            <dt>{t('stage')}</dt>
            <dd>{t('stageValue')}</dd>
          </div>
          <div>
            <dt>{t('api')}</dt>
            <dd>
              <a href="/api/v1/status">
                /api/v1/status <span aria-hidden="true">↗</span>
              </a>
            </dd>
          </div>
        </dl>
      </section>
    {/if}
  </div>
</AppShell>
