<script lang="ts">
  import { translate, type Locale } from './i18n';
  import type { Availability } from './server-types';
  let {
    servers = [],
    locale,
    myServer = '',
  }: { servers?: Availability[]; locale: Locale; myServer?: string } = $props();
</script>

<div class="server-badges">
  {#each servers as server}<span
      class={[
        'server-badge',
        {
          'my-server': server.server_id === myServer,
          uncertain: server.status === 'uncertain',
        },
      ]}
      title={translate(
        locale,
        server.status === 'available'
          ? 'availabilityAvailable'
          : server.status === 'missing'
            ? 'availabilityMissing'
            : 'availabilityUncertain',
      )}
    >
      {server.name}{server.status === 'uncertain'
        ? ' ?'
        : server.status === 'missing'
          ? ' −'
          : ''}{#if server.server_id === myServer}
        · {translate(locale, 'myServer')}{/if}
    </span>{/each}
</div>
