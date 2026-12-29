<script lang="ts">
  import { onMount } from 'svelte';
  import { translate, type Locale, type Key } from './i18n';
  import Icon from './Icon.svelte';
  import MetadataReview from './MetadataReview.svelte';
  import Follow from './Follow.svelte';
  import LibrarySearch from './LibrarySearch.svelte';
  import ServerFilter from './ServerFilter.svelte';
  import ServerBadges from './ServerBadges.svelte';
  import { api, type Availability, type Server } from './server-types';
  import { fileSize, type FileItem } from './file-comparison';
  import { remoteEpisodes } from './wanted';
  import TitleComparison from './TitleComparison.svelte';
  type Title = {
    servers?: Availability[];
    id: string;
    name: string;
    category: string;
    year?: number;
    overview?: string;
    provenance: string;
    provider_ids: Record<string, string>;
    match_status: string;
    file_count: number;
    source_label: string;
    has_artwork?: boolean;
    metadata_url?: string;
  };
  type Source = {
    id: string;
    label: string;
    path: string;
    category: string;
    status: string;
    file_count: number;
    last_success: string | null;
    last_error: string;
    stats: { media?: number };
  };
  let {
    locale,
    mode = 'overview',
    readOnly,
    titleID = '',
    showFlags = false,
  }: {
    locale: Locale;
    readOnly: boolean;
    mode?: 'overview' | 'sources' | 'detail';
    titleID?: string;
    showFlags?: boolean;
  } = $props();
  const t = (key: Key) => translate(locale, key);
  let titles = $state<Title[]>([]);
  let sources = $state<Source[]>([]);
  let detail = $state<
    | (Title & {
        files: FileItem[];
        members?: {
          id: string;
          name: string;
          source_id: string;
          server_id: string;
        }[];
      })
    | null
  >(null);
  let search = $state('');
  let category = $state('');
  let server = $state('');
  let servers = $state<Server[]>([]);
  let myServer = $state('');
  let initializingFilter = $state(false);
  const myServerKey = 'lookout.myServer';
  let mergeID = $state('');
  let offset = $state(0);
  let total = $state(0);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  const limit = 48;
  let version = 0;
  const categories: [string, Key][] = [
    ['', 'all'],
    ['movie', 'movieCategory'],
    ['series', 'seriesCategory'],
    ['anime_movie', 'animeMovieCategory'],
    ['anime_series', 'animeSeriesCategory'],
  ];
  const categoryLabel = (value: string) =>
    t(categories.find(([id]) => id === value)?.[1] || 'all');
  const statusLabel = (value: string) =>
    t(
      (
        {
          ready: 'readyStatus',
          pending: 'pendingStatus',
          scanning: 'scanningStatus',
          error: 'errorStatus',
          review: 'reviewStatus',
          interrupted: 'interruptedStatus',
        } as Record<string, Key>
      )[value] || 'pendingStatus',
    );
  async function json(url: string, init?: RequestInit) {
    const r = await fetch(url, {
      ...init,
      cache: 'no-store',
      signal: AbortSignal.timeout(10000),
    });
    if (!r.ok) throw new Error('request failed');
    return r.json();
  }
  async function load() {
    const current = ++version;
    loading = true;
    error = '';
    try {
      if (mode === 'detail') {
        detail = await json('/api/v1/titles/' + encodeURIComponent(titleID));
      } else if (mode === 'overview') {
        const q = new URLSearchParams({
          q: search,
          category,
          server,
          limit: String(limit),
          offset: String(offset),
        });
        const data = await json('/api/v1/titles?' + q);
        if (current !== version) return;
        titles = data.items;
        total = data.total;
      }
      const data = await json('/api/v1/sources');
      if (current === version) sources = data.items;
    } catch {
      if (current === version) error = 'libraryError';
    } finally {
      if (current === version) loading = false;
    }
  }
  const destination = $derived(servers.find((s) => s.id === myServer));
  const episodes = $derived(
    detail && destination && detail.category.includes('series')
      ? remoteEpisodes(detail.files, detail.servers ?? [], myServer)
      : [],
  );
  const remoteMovie = $derived(
    detail &&
      !detail.category.includes('series') &&
      detail.servers?.some(
        (s) => s.server_id !== myServer && s.status === 'available',
      ) &&
      !detail.servers.some(
        (s) => s.server_id === myServer && s.status === 'available',
      ),
  );
  let selectedEpisode = $state(0);
  async function wanted(
    destination_server_id?: string,
    target?: { season: number; episode: number },
  ) {
    if (!detail) return;
    try {
      await api('/api/v1/wanted', {
        name: detail.name,
        category: detail.category.includes('series') ? 'series' : 'movie',
        year: detail.year,
        provider_ids: detail.provider_ids,
        destination_server_id,
        ...target,
      });
      notice = 'wantedSaved';
    } catch {
      error = 'libraryError';
    }
  }
  async function identity(id: string, target: string) {
    try {
      await api('/api/v1/titles/' + id + '/identity', { target_id: target });
      await load();
    } catch {
      error = 'libraryError';
    }
  }
  async function filter(value: string) {
    category = value;
    offset = 0;
    await load();
  }
  function reloadServerFilter() {
    offset = 0;
    void load();
  }
  function saveMyServer(id: string) {
    myServer = id;
    try {
      if (id) localStorage.setItem(myServerKey, id);
      else localStorage.removeItem(myServerKey);
    } catch {
      /* preferences remain usable when storage is unavailable */
    }
  }
  async function initializeLibrary() {
    let saved = '';
    try {
      saved = localStorage.getItem(myServerKey) ?? '';
    } catch {
      /* use defaults */
    }
    // Only the initial filtered title request depends on the configured IDs.
    const waitForServers = mode === 'overview' && Boolean(saved);
    if (!waitForServers) void load();
    if (mode === 'detail' && !saved) return;
    initializingFilter = waitForServers;
    try {
      const data = await api('/api/v1/servers');
      servers = data.items;
      if (servers.some(({ id }) => id === saved)) {
        myServer = saved;
        if (mode === 'overview') server = saved;
      }
    } catch {
      // Keep the saved preference through temporary server list failures.
    } finally {
      initializingFilter = false;
      if (waitForServers) void load();
    }
  }
  async function scan(id: string) {
    notice = '';
    try {
      await json('/api/v1/sources/' + encodeURIComponent(id) + '/scan', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: '{}',
      });
      notice = 'scanQueued';
      await load();
    } catch {
      error = 'libraryError';
    }
  }
  onMount(() => {
    if (mode !== 'sources') {
      void initializeLibrary();
      return;
    }
    void load();
    const timer = setInterval(() => {
      if (mode === 'sources') void load();
    }, 15000);
    return () => clearInterval(timer);
  });
</script>

{#if error}<p class="catalogue-message" role="alert">
    {t(error as Key)}
    <button onclick={() => void load()}>{t('refresh')}</button>
  </p>{/if}
{#if notice}<p class="catalogue-message" role="status">
    {t(notice as Key)}
  </p>{/if}
{#if mode === 'sources'}
  <section class="catalogue-intro">
    <h2>{t('sources')}</h2>
    <p>
      {t('readOnly')} · {sources
        .reduce((n, s) => n + s.file_count, 0)
        .toLocaleString(locale)}
      {t('files')}
    </p>
  </section>
  <div class="source-list">
    {#each sources as source}<article class="source-card">
        <div class="section-heading">
          <h3>{source.label}</h3>
          <span
            class={[
              'source-status',
              {
                'source-warning':
                  source.status === 'error' || source.status === 'review',
              },
            ]}
          >
            {statusLabel(source.status)}
          </span>
        </div>
        <p class="source-path">{source.path}</p>
        <p>
          {categoryLabel(source.category)} · {source.file_count.toLocaleString(
            locale,
          )}
          {t('files')}
        </p>
        <p class="source-date">
          {t('lastScan')}: {source.last_success
            ? new Intl.DateTimeFormat(locale, {
                dateStyle: 'medium',
                timeStyle: 'short',
              }).format(new Date(source.last_success))
            : t('neverScanned')}
        </p>
        {#if source.last_error}<p class="source-warning">
            {source.last_error}
          </p>{/if}{#if !readOnly}<button
            class="catalogue-button"
            disabled={source.status === 'scanning'}
            onclick={() => void scan(source.id)}
          >
            <Icon kind="refresh" size={16} />{t('scanNow')}
          </button>{/if}
      </article>{/each}
  </div>
  {#if !loading && !sources.length}<p>{t('sourceEmpty')}</p>{/if}
{:else if mode === 'detail'}
  <a class="back-link" href="/">← {t('backLibrary')}</a>
  {#if detail}<section class="catalogue-intro">
      <p class="eyebrow">{categoryLabel(detail.category)}</p>
      <h2>{detail.name}</h2>
      <p>
        {detail.year || t('unknownYear')} · {detail.file_count.toLocaleString(
          locale,
        )}
        {t('files')} · {detail.source_label}
      </p>
      {#if detail.overview}<p class="title-description">
          {detail.overview}
        </p>{/if}
      <p class="metadata-note">
        {#if detail.match_status === 'review'}<strong>
            {t('needsReview')}
          </strong> ·
        {/if}
        {t('metadataSource')}: {detail.provenance === 'filename'
          ? t('unknownMetadata')
          : detail.provenance}
      </p>
    </section>
    <section>
      {#if detail.metadata_url}<p class="metadata-note">
          <a href={detail.metadata_url} target="_blank" rel="noreferrer">
            {t('providerAttribution')} ↗
          </a>
        </p>{/if}{#if detail.category === 'series' || detail.category === 'anime_series'}<Follow
          {locale}
          titleID={detail.id}
          {readOnly}
        />{#if !readOnly}<MetadataReview
            {locale}
            titleID={detail.id}
            name={detail.name}
          />{/if}{/if}
      <h3>{t('serverCopies')}</h3>
      <div class="source-list">
        {#each detail.servers || [] as host}<article class="source-card">
            <h4>{host.name}</h4>
            {#if host.server_id === myServer}
              <span class="server-badge my-server">{t('myServer')}</span>
            {/if}
            <p>
              {t(
                host.status === 'available'
                  ? 'availabilityAvailable'
                  : host.status === 'missing'
                    ? 'availabilityMissing'
                    : 'availabilityUncertain',
              )} · {host.files}
              {t('files')}
            </p>
            <p>{t('gapLocal')}: {host.seasons.join(', ') || '—'}</p>
            <p class="metadata-note">
              {t('lastScan')}: {host.last_success
                ? new Date(host.last_success).toLocaleString(locale)
                : t('neverScanned')}
            </p>
          </article>{/each}
      </div>
      <TitleComparison
        files={detail.files}
        isSeries={detail.category === 'series' ||
          detail.category === 'anime_series'}
        {locale}
        {showFlags}
      />
      {#if !readOnly}<button
          class="catalogue-button"
          onclick={() => void wanted()}
        >
          {t('addWanted')}
        </button>
        {#if destination && detail.match_status !== 'review'}
          {#if episodes.length}
            <label>
              {t('episode')}
              <select bind:value={selectedEpisode}>
                {#each episodes as target, i}
                  <option value={i}>
                    {t('season')}
                    {target.season} · {t('episode')}
                    {target.episode}
                  </option>
                {/each}
              </select>
            </label>
          {/if}
          {#if episodes.length || remoteMovie}
            <button
              class="catalogue-button"
              onclick={() => void wanted(myServer, episodes[selectedEpisode])}
            >
              {t('wantOnServer')} · {destination.name}
            </button>
          {/if}
        {/if}
        <details class="source-card">
          <summary>{t('identityReview')}</summary>
          <p>{t('identityHint')}</p>
          <form
            onsubmit={(e) => {
              e.preventDefault();
              if (detail) void identity(detail.id, mergeID);
            }}
          >
            <label>
              {t('mergeTitle')}<input bind:value={mergeID} required />
            </label><button class="catalogue-button">
              {t('saveSettings')}
            </button>
          </form>
          {#each detail.members || [] as member}<p>
              {member.source_id} · <code>{member.id}</code>
              <button
                class="text-button"
                onclick={() => void identity(member.id, '')}
              >
                {t('splitTitle')}
              </button>
            </p>{/each}
        </details>
      {/if}
      <h3>{t('observedFiles')}</h3>
      {#if detail.files.some((f) => f.storage === 'zip')}<p
          class="metadata-note"
        >
          {t('archivedNote')}
        </p>{/if}
      <ul class="observed-files">
        {#each detail.files as file}{const bytes = $derived(fileSize(file))}
          <li>
            <div class="file-name">
              {#if file.server_name}<strong>{file.server_name}</strong> ·
              {/if}{file.reported_path ||
                file.relative_path}{#if file.archive_member}!/{file.archive_member}{/if}
            </div>
            <div class="file-note">
              {#if file.adapter && file.adapter !== 'sftp'}<strong>
                  {file.adapter}
                </strong> ·
              {/if}{#if file.storage === 'zip'}<strong>
                  {t('archivedMedia')}
                </strong> ·
              {/if}
              {#if file.episodes?.length}{t('season')}
                {file.season} · {t('episode')}
                {file.episodes.join(', ')}{:else}{t('unknownNumbering')}{/if} · {bytes ==
              null
                ? t('comparisonUnknown')
                : (bytes / 1024 ** 3).toLocaleString(locale, {
                    maximumFractionDigits: 2,
                  }) + ' GiB'}
            </div>
          </li>{/each}
      </ul>
    </section>{/if}
{:else}
  <section
    class="library-toolbar"
    aria-label={t('library')}
    inert={initializingFilter}
  >
    <div class="library-totals">
      <strong data-testid="library-total">
        {total.toLocaleString(locale)}
      </strong>
      {t('titles')}<span>
        · {sources.reduce((n, s) => n + s.file_count, 0).toLocaleString(locale)}
        {t('files')}
      </span>
    </div>
    <ServerFilter
      {locale}
      options={servers}
      bind:value={server}
      onchange={reloadServerFilter}
    />
    {#if servers.length}
      <label class="server-filter">
        {t('myServer')}
        <select
          value={myServer}
          onchange={(event) => {
            const id = event.currentTarget.value;
            saveMyServer(id);
            server = id;
            reloadServerFilter();
          }}
        >
          <option value="">{t('noMyServer')}</option>
          {#each servers as option (option.id)}
            <option value={option.id}>{option.name}</option>
          {/each}
        </select>
      </label>
    {/if}
    <LibrarySearch
      {locale}
      {category}
      {server}
      bind:value={search}
      onSearch={() => {
        offset = 0;
        void load();
      }}
    />
    <div class="category-filters" role="group" aria-label={t('library')}>
      {#each categories as [id, key]}<button
          class={{ chosen: category === id }}
          aria-pressed={category === id}
          onclick={() => void filter(id)}
        >
          {t(key)}
        </button>{/each}
    </div>
  </section>
  {#if loading}<p class="catalogue-message" role="status">
      {t('loadingLibrary')}
    </p>{/if}
  <div class="title-grid">
    {#each titles as title}<a class="title-card" href={'/titles/' + title.id}>
        <div class="title-art" aria-hidden="true">
          {#if title.has_artwork}<img
              src={'/api/v1/titles/' + title.id + '/artwork'}
              alt=""
              loading="lazy"
              onerror={(e) =>
                ((e.currentTarget as HTMLImageElement).style.display = 'none')}
            />{/if}
          <Icon
            kind={title.category.includes('series') ? 'system' : 'library'}
            size={34}
          /><span>{categoryLabel(title.category)}</span>
        </div>
        <div class="title-card-text">
          <h3>{title.name}</h3>
          <ServerBadges servers={title.servers} {locale} {myServer} />
          <p>
            {title.year ? title.year + ' · ' : ''}{title.file_count}
            {t('files')}
          </p>
          <small>
            {#if title.match_status === 'review'}<strong>
                {t('needsReview')}
              </strong> ·
            {/if}{title.provenance === 'filename'
              ? t('unknownMetadata')
              : title.provenance}
          </small>
        </div>
      </a>{/each}
  </div>
  {#if !loading && !titles.length}<div class="empty-card">
      <h3>{sources.length ? t('noResults') : t('sourceEmpty')}</h3>
      <p>{sources.length ? t('noResultsHint') : t('sourceEmptyHint')}</p>
    </div>{/if}
  {#if total > limit}<nav class="pagination" aria-label={t('page')}>
      <button
        disabled={offset === 0 || loading}
        onclick={() => {
          offset = Math.max(0, offset - limit);
          void load();
          window.scrollTo(0, 0);
        }}
      >
        {t('previous')}
      </button><span>
        {Math.floor(offset / limit) + 1}
        {t('of')}
        {Math.ceil(total / limit)}
      </span><button
        disabled={offset + limit >= total || loading}
        onclick={() => {
          offset += limit;
          void load();
          window.scrollTo(0, 0);
        }}
      >
        {t('nextPage')}
      </button>
    </nav>{/if}
{/if}
