<script lang="ts">
  import { onDestroy } from 'svelte';
  import { translate, type Key, type Locale } from './i18n';

  type Choice = {
    id: string;
    name: string;
    kind: string;
    scan_available?: boolean;
  };
  type Entry = { id: string; name: string; directory?: boolean };
  type Status = {
    state: 'idle' | 'copying' | 'failed' | 'copied';
    name?: string;
    bytes?: number;
    sha256?: string;
    scan?: 'requested' | 'failed';
    error?: string;
  };

  let { locale, enabled }: { locale: Locale; enabled: boolean } = $props();
  const t = (key: Key) => translate(locale, key);
  const endpoint = '/api/v1/transfers';
  let token = $state('');
  let unlocked = $state(false);
  let sources = $state<Choice[]>([]);
  let destinations = $state<Choice[]>([]);
  let source = $state('');
  let destination = $state('');
  let sourceFolder = $state('');
  let destinationFolder = $state('');
  let query = $state('');
  let entries = $state<Entry[]>([]);
  let selected = $state<Entry>();
  let scan = $state(false);
  let busy = $state(false);
  let loading = $state(false);
  let status = $state<Status>({ state: 'idle' });
  let error = $state('');
  let timer: ReturnType<typeof setTimeout>;
  let active = true;
  let requestID = 0;
  let sourceChoice = $derived(sources.find((value) => value.id === source));
  let destinationChoice = $derived(
    destinations.find((value) => value.id === destination),
  );
  let isSFTP = $derived(sourceChoice?.kind === 'sftp');

  onDestroy(() => {
    active = false;
    clearTimeout(timer);
  });

  async function request<T>(suffix: string, body?: unknown): Promise<T> {
    const headers: Record<string, string> = {
      Authorization: 'Bearer ' + token.trim(),
    };
    if (body !== undefined) headers['Content-Type'] = 'application/json';
    const response = await fetch(endpoint + suffix, {
      method: body === undefined ? 'GET' : 'POST',
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      cache: 'no-store',
      signal: AbortSignal.timeout(12000),
    });
    if (response.status === 401) throw new Error(t('transferInvalidToken'));
    const payload = await response.json();
    if (!response.ok)
      throw new Error(payload.error?.message || t('transferError'));
    return payload;
  }

  function showError(reason: unknown) {
    error = reason instanceof Error ? reason.message : t('transferError');
  }

  async function unlock() {
    busy = true;
    error = '';
    try {
      const result = await request<{
        sources: Choice[];
        destinations: Choice[];
      }>('');
      sources = result.sources;
      destinations = result.destinations;
      source = sources[0]?.id || '';
      destination = destinations[0]?.id || '';
      unlocked = true;
      void loadFiles();
      void refresh();
    } catch (reason) {
      showError(reason);
    } finally {
      busy = false;
    }
  }

  async function loadFiles() {
    const currentRequest = ++requestID;
    loading = true;
    selected = undefined;
    entries = [];
    error = '';
    try {
      const params = new URLSearchParams({
        source,
        folder: sourceFolder,
        q: query.trim(),
      });
      const result = await request<{ items: Entry[] }>('/files?' + params);
      if (currentRequest === requestID) entries = result.items;
    } catch (reason) {
      if (currentRequest === requestID) showError(reason);
    } finally {
      if (currentRequest === requestID) loading = false;
    }
  }

  function changeFolder(folder: string) {
    sourceFolder = folder;
    query = '';
    void loadFiles();
  }

  async function refresh() {
    try {
      status = await request<Status>('/status');
    } catch (reason) {
      showError(reason);
    } finally {
      if (active && status.state === 'copying')
        timer = setTimeout(refresh, 1500);
    }
  }

  async function copy() {
    if (!selected) return;
    busy = true;
    error = '';
    clearTimeout(timer);
    try {
      status = await request<Status>('', {
        source,
        item: selected.id,
        destination,
        folder: destinationFolder.trim(),
        scan,
      });
    } catch (reason) {
      showError(reason);
    } finally {
      busy = false;
      await refresh();
    }
  }
</script>

<section class="catalogue-intro">
  <h2>{t('transfers')}</h2>
  <p>{t(enabled ? 'transferIntro' : 'transferDisabled')}</p>
</section>
{#if enabled}
  {#if !unlocked}
    <form
      class="source-card connection-form"
      onsubmit={(e) => {
        e.preventDefault();
        void unlock();
      }}
    >
      <label>
        {t('transferToken')}<input
          bind:value={token}
          type="password"
          maxlength="128"
          required
          autocomplete="off"
        />
      </label>
      <button class="catalogue-button" disabled={busy}>
        {t('transferUnlock')}
      </button>
    </form>
  {:else}
    <div class="transfer-grid">
      <section class="source-card connection-form">
        <h3>{t('transferSource')}</h3>
        <label>
          {t('transferSource')}
          <select bind:value={source} onchange={() => changeFolder('')}>
            {#each sources as item (item.id)}
              <option value={item.id}>
                {item.name} ({item.kind === 'sftp' ? 'SFTP' : 'Jellyfin'})
              </option>
            {/each}
          </select>
        </label>
        <form
          class="transfer-search"
          onsubmit={(e) => {
            e.preventDefault();
            void loadFiles();
          }}
        >
          <label>
            {t(isSFTP ? 'transferFilter' : 'transferSearch')}<input
              bind:value={query}
              maxlength="250"
            />
          </label>
          <button type="submit" class="catalogue-button" disabled={loading}>
            {t('transferFind')}
          </button>
        </form>
        {#if isSFTP && sourceFolder}
          <div class="transfer-location">
            <button
              type="button"
              class="text-button"
              onclick={() =>
                changeFolder(sourceFolder.split('/').slice(0, -1).join('/'))}
            >
              {t('transferParent')}
            </button>
            <span>{sourceFolder}</span>
          </div>
        {/if}
        {#if loading}
          <p role="status">{t('transferLoading')}</p>
        {:else if entries.length}
          <ul class="transfer-items">
            {#each entries as entry (entry.id)}
              <li>
                <button
                  type="button"
                  aria-pressed={entry.directory
                    ? undefined
                    : selected?.id === entry.id}
                  onclick={() =>
                    entry.directory
                      ? changeFolder(entry.id)
                      : (selected = entry)}
                >
                  {entry.name}{entry.directory ? '/' : ''}
                </button>
              </li>
            {/each}
          </ul>
        {:else if !error}
          <p>{t('transferNoFiles')}</p>
        {/if}
      </section>
      <form
        class="source-card connection-form"
        onsubmit={(e) => {
          e.preventDefault();
          void copy();
        }}
      >
        <h3>{t('transferDestination')}</h3>
        <label>
          {t('transferDestination')}
          <select
            bind:value={destination}
            onchange={() => {
              scan = false;
              destinationFolder = '';
            }}
          >
            {#each destinations as item (item.id)}
              <option value={item.id}>
                {item.name} ({t(
                  item.kind === 'sftp' ? 'transferSFTP' : 'transferMount',
                )})
              </option>
            {/each}
          </select>
        </label>
        <label>
          {t('transferSubfolder')}<input
            bind:value={destinationFolder}
            maxlength="4096"
          />
        </label>
        <p class="metadata-note">{t('transferSubfolderHint')}</p>
        {#if destinationChoice?.scan_available}
          <label class="transfer-scan">
            <input type="checkbox" bind:checked={scan} />{t('transferScan')}
          </label>
        {/if}
        {#if selected}<p>
            {t('transferSelected')} <strong>{selected.name}</strong>
          </p>{/if}
        <button
          class="catalogue-button"
          disabled={!selected ||
            !destination ||
            busy ||
            status.state === 'copying'}
        >
          {t('transferCopy')}
        </button>
      </form>
    </div>

    <section class="source-card transfer-status" aria-live="polite">
      <h3>{t('transferStatus')}</h3>
      {#if status.state === 'copying'}
        <p>{t('transferCopying')}</p>
      {:else if status.state === 'copied'}
        <p>
          {t('transferCopied')} <strong>{status.name}</strong>
          ({status.bytes?.toLocaleString(locale)}
          {t('transferBytes')})
        </p>
        {#if status.scan}
          <p>
            {t(
              status.scan === 'requested'
                ? 'transferScanRequested'
                : 'transferScanFailed',
            )}
          </p>
        {/if}
        <details>
          <summary>SHA-256</summary><code>{status.sha256}</code>
        </details>
      {:else if status.state === 'failed'}
        <p>{t('transferFailed')} {status.error}</p>
      {:else}
        <p>{t('transferReady')}</p>
      {/if}
    </section>
  {/if}
  {#if error}<p role="alert">{error}</p>{/if}
{/if}

<style>
  .transfer-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 20rem), 1fr));
    gap: 1rem;
    align-items: start;
  }
  .transfer-grid > *,
  .transfer-status {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .transfer-status {
    margin-top: 1rem;
  }
  .transfer-search {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: 0.5rem;
  }
  .transfer-search label {
    flex: 1 1 10rem;
  }
  .transfer-location {
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .transfer-items {
    list-style: none;
    padding: 0;
    margin: 0.25rem 0 0;
    max-height: 18rem;
    overflow: auto;
  }
  .transfer-items li button {
    width: 100%;
    padding: 0.5rem;
    text-align: start;
    overflow-wrap: anywhere;
  }
  .transfer-items li button[aria-pressed='true'] {
    outline: 2px solid currentColor;
    outline-offset: -2px;
    font-weight: 700;
  }
  .transfer-scan {
    display: flex;
    align-items: baseline;
    gap: 0.5rem;
  }
  .transfer-scan input {
    width: auto;
  }
</style>
