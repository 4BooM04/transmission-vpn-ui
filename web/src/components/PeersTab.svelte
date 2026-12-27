<script lang="ts">
  import { countryFlag, formatSpeed } from '../lib/format';
  import { lookupGeoIP } from '../lib/api';
  import type { Country, PeerInfo } from '../lib/types';

  interface Props {
    peers: PeerInfo[];
  }

  let { peers }: Props = $props();

  let geoMap = $state<Record<string, Country>>({});
  let sortKey = $state<'rateToClient' | 'rateToPeer' | 'progress' | 'country' | 'address'>('rateToClient');
  let sortDesc = $state(true);

  $effect(() => {
    const ips = peers.map((p) => p.address);
    if (ips.length === 0) return;
    lookupGeoIP(ips).then((res) => {
      geoMap = res;
    });
  });

  const countrySummary = $derived.by(() => {
    const counts = new Map<string, { iso: string; name: string; count: number }>();
    for (const p of peers) {
      const c = geoMap[p.address] ?? { iso: '', name: 'Unknown' };
      const key = c.iso || 'UNK';
      const cur = counts.get(key) ?? { iso: c.iso, name: c.name, count: 0 };
      cur.count += 1;
      counts.set(key, cur);
    }
    return [...counts.values()].sort((a, b) => b.count - a.count);
  });

  const sortedPeers = $derived.by(() => {
    const copy = [...peers];
    copy.sort((a, b) => {
      let cmp = 0;
      if (sortKey === 'country') {
        const ca = geoMap[a.address]?.name ?? 'Unknown';
        const cb = geoMap[b.address]?.name ?? 'Unknown';
        cmp = ca.localeCompare(cb);
      } else if (sortKey === 'address') {
        cmp = a.address.localeCompare(b.address);
      } else {
        cmp = a[sortKey] - b[sortKey];
      }
      return sortDesc ? -cmp : cmp;
    });
    return copy;
  });

  function toggleSort(key: typeof sortKey) {
    if (sortKey === key) {
      sortDesc = !sortDesc;
    } else {
      sortKey = key;
      sortDesc = key !== 'country' && key !== 'address';
    }
  }
</script>

{#if peers.length === 0}
  <div class="empty">No peers currently connected.</div>
{:else}
  <div class="summary-bar">
    {#each countrySummary as item}
      <span class="chip">
        <span>{countryFlag(item.iso)}</span>
        <span>{item.name}</span>
        <strong>{item.count}</strong>
      </span>
    {/each}
  </div>

  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th onclick={() => toggleSort('country')}>Country</th>
          <th onclick={() => toggleSort('address')}>IP : Port</th>
          <th>Client</th>
          <th>Flags</th>
          <th onclick={() => toggleSort('progress')}>Progress</th>
          <th onclick={() => toggleSort('rateToClient')}>Down</th>
          <th onclick={() => toggleSort('rateToPeer')}>Up</th>
        </tr>
      </thead>
      <tbody>
        {#each sortedPeers as p}
          {@const c = geoMap[p.address] ?? { iso: '', name: '...' }}
          <tr>
            <td>
              <div class="country-cell">
                <span class="flag">{countryFlag(c.iso)}</span>
                <span>{c.name}</span>
                {#if c.iso}
                  <span class="iso mono">{c.iso}</span>
                {/if}
              </div>
            </td>
            <td class="mono">{p.address}:{p.port}</td>
            <td class="client">{p.clientName || 'Unknown'}</td>
            <td class="mono flags">{p.flagStr || '—'}{p.isEncrypted ? ' 🔒' : ''}{p.isUTP ? ' uTP' : ''}</td>
            <td class="mono">{(p.progress * 100).toFixed(1)}%</td>
            <td class="mono dl">{formatSpeed(p.rateToClient)}</td>
            <td class="mono ul">{formatSpeed(p.rateToPeer)}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}

<style>
  .empty {
    padding: 20px;
    color: var(--muted);
    text-align: center;
  }

  .summary-bar {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-bottom: 10px;
  }

  .chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 2px 8px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 999px;
    font-size: 12px;
  }

  .table-wrap {
    overflow-x: auto;
  }

  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 12.5px;
  }

  th, td {
    text-align: left;
    padding: 6px 8px;
    border-bottom: 1px solid var(--border);
    white-space: nowrap;
  }

  th {
    color: var(--muted);
    font-weight: 600;
    cursor: pointer;
    user-select: none;
  }

  th:hover {
    color: var(--text);
  }

  .country-cell {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .iso {
    font-size: 11px;
    color: var(--muted);
  }

  .client {
    max-width: 180px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .flags { color: var(--muted); }
  .dl { color: #60a5fa; }
  .ul { color: #4ade80; }
</style>
