<script lang="ts">
  import { countryFlag, formatAge, formatBytes } from '../lib/format';
  import TunnelSwitcher from './TunnelSwitcher.svelte';
  import type { VpnStatus } from '../lib/types';

  interface Props {
    vpn: VpnStatus | null;
    refreshing: boolean;
    onRefresh: () => void;
    onClose: () => void;
  }

  let { vpn, refreshing, onRefresh, onClose }: Props = $props();
</script>

<!-- svelte-ignore a11y_click_events_have_key_events a11y_no_static_element_interactions -->
<div class="backdrop" onclick={onClose}>
  <aside class="drawer" onclick={(e) => e.stopPropagation()}>
    <div class="drawer-head">
      <h3>Transmission VPN &amp; Routing</h3>
      <div class="head-actions">
        <button onclick={onRefresh} disabled={refreshing}>
          {refreshing ? 'Probing...' : 'Re-check'}
        </button>
        <button onclick={onClose}>✕</button>
      </div>
    </div>

    {#if !vpn}
      <p class="muted">Loading VPN status...</p>
    {:else}
      <div class="verdict-box {vpn.verdict === 'SAFE' ? 'ok' : vpn.verdict === 'WARNING' ? 'warn' : 'danger'}">
        <div class="verdict-title">
          <strong>{vpn.verdict}</strong>
          <span class="mono">Checked {new Date(vpn.checkedAt).toLocaleTimeString()}</span>
        </div>
        <ul>
          {#each vpn.reasons as reason}
            <li>{reason}</li>
          {/each}
        </ul>
      </div>

      <TunnelSwitcher onSwitched={onRefresh} />

      <div class="section">
        <h4>Exposed Torrent Peer Identity (UID {vpn.uid})</h4>
        <div class="kv">
          <span>Exposed IP</span>
          <span class="mono">
            {countryFlag(vpn.exposedCountry?.iso)}
            {vpn.exposedIp || 'Unavailable'}
            {vpn.exposedCountry?.name ? `(${vpn.exposedCountry.name} · ${vpn.exposedCountry.iso})` : ''}
          </span>
        </div>
        <div class="kv">
          <span>Router Direct WAN IP</span>
          <span class="mono">
            {#if vpn.wanIp}
              {countryFlag(vpn.wanCountry?.iso)} {vpn.wanIp} ({vpn.wanCountry?.name || 'Unknown'})
            {:else}
              Unavailable
            {/if}
          </span>
        </div>
        <div class="kv">
          <span>Leak Check (Exposed ≠ WAN)</span>
          <span class={vpn.ipMatchesWan ? 'bad' : 'good'}>
            {vpn.ipMatchesWan ? 'LEAK: Matches WAN!' : 'OK (Isolated)'}
          </span>
        </div>
      </div>

      <div class="section">
        <h4>Policy Routing &amp; Killswitch</h4>
        <div class="kv">
          <span>ip rule (uidrange {vpn.uid})</span>
          <span class="mono">{vpn.routingTable ? `table ${vpn.routingTable}` : 'MISSING'}</span>
        </div>
        <div class="kv">
          <span>Target Interface</span>
          <span class="mono">{vpn.interface || 'NONE'} ({vpn.tunnelIp || 'no ip'})</span>
        </div>
        <div class="kv">
          <span>Blackhole Killswitch</span>
          <span class={vpn.killswitchActive ? 'good' : 'bad'}>
            {vpn.killswitchActive ? 'Active (blackhole default)' : 'MISSING'}
          </span>
        </div>
        <div class="kv">
          <span>Transmission bind-address-ipv4</span>
          <span class="mono {vpn.bindMatchesTunnel ? 'good' : 'bad'}">
            {vpn.bindAddressIpv4 || 'unset'}
          </span>
        </div>
      </div>

      <div class="section">
        <h4>WireGuard Tunnel ({vpn.interface || '—'})</h4>
        <div class="kv">
          <span>Endpoint</span>
          <span class="mono">
            {#if vpn.wgEndpoint}
              {countryFlag(vpn.wgEndpointCountry?.iso)}
              {vpn.wgEndpoint}
              {vpn.wgEndpointCountry?.name ? `(${vpn.wgEndpointCountry.name} · ${vpn.wgEndpointCountry.iso})` : ''}
            {:else}
              —
            {/if}
          </span>
        </div>
        <div class="kv">
          <span>Latest Handshake</span>
          <span class="mono">{formatAge(vpn.handshakeAgeSec)}</span>
        </div>
        <div class="kv">
          <span>Tunnel Transfer</span>
          <span class="mono">↓ {formatBytes(vpn.wgRxBytes)} · ↑ {formatBytes(vpn.wgTxBytes)}</span>
        </div>
      </div>
    {/if}
  </aside>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.55);
    display: flex;
    justify-content: flex-end;
    z-index: 50;
  }

  .drawer {
    width: min(460px, 100vw);
    height: 100%;
    background: var(--surface);
    border-left: 1px solid var(--border);
    padding: 16px;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 16px;
  }

  .drawer-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }

  .drawer-head h3 {
    margin: 0;
    font-size: 16px;
  }

  .head-actions {
    display: flex;
    gap: 8px;
  }

  .verdict-box {
    padding: 12px;
    border-radius: var(--radius);
    border: 1px solid;
  }

  .verdict-box.ok {
    background: rgba(34, 197, 94, 0.1);
    border-color: rgba(34, 197, 94, 0.35);
  }

  .verdict-box.warn {
    background: rgba(245, 158, 11, 0.1);
    border-color: rgba(245, 158, 11, 0.35);
  }

  .verdict-box.danger {
    background: rgba(239, 68, 68, 0.12);
    border-color: rgba(239, 68, 68, 0.45);
  }

  .verdict-title {
    display: flex;
    justify-content: space-between;
    margin-bottom: 6px;
  }

  .verdict-box ul {
    margin: 0;
    padding-left: 18px;
  }

  .section {
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 12px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .section h4 {
    margin: 0 0 2px 0;
    font-size: 12px;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--muted);
  }

  .kv {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    font-size: 12.5px;
  }

  .kv > span:first-child {
    color: var(--muted);
  }

  .good { color: #4ade80; font-weight: 600; }
  .bad { color: #f87171; font-weight: 600; }
</style>
