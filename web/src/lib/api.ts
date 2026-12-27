import type { Country, DirectoriesResponse, DirNode, DiskStats, SwitchStatus, TunnelsResponse, VpnStatus } from './types';

export async function fetchVpnStatus(refresh = false): Promise<VpnStatus> {
  const url = refresh ? '/api/vpn-status?refresh=1' : '/api/vpn-status';
  const res = await fetch(url);
  if (!res.ok) throw new Error(`VPN status HTTP ${res.status}`);
  return res.json();
}

export async function fetchSystemStats(): Promise<DiskStats> {
  const res = await fetch('/api/system');
  if (!res.ok) throw new Error(`System stats HTTP ${res.status}`);
  return res.json();
}

export async function fetchDirectories(): Promise<DirNode> {
  const res = await fetch('/api/directories');
  if (!res.ok) throw new Error(`Directories HTTP ${res.status}`);
  const data: DirectoriesResponse = await res.json();
  return data.root;
}

export async function createSubfolder(
  parentPath: string,
  name: string
): Promise<{ root: DirNode; createdPath: string }> {
  const res = await fetch('/api/directories', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ parentPath, name })
  });
  if (!res.ok) {
    const msg = await res.text();
    throw new Error(msg.trim() || `Create folder HTTP ${res.status}`);
  }
  const data: DirectoriesResponse = await res.json();
  return { root: data.root, createdPath: data.createdPath ?? `${parentPath}/${name}` };
}

const geoCache = new Map<string, Country>();

export async function lookupGeoIP(ips: string[]): Promise<Record<string, Country>> {
  const missing = [...new Set(ips)].filter((ip) => ip && !geoCache.has(ip));
  if (missing.length > 0) {
    const res = await fetch('/api/geoip', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ips: missing })
    });
    if (res.ok) {
      const data: Record<string, Country> = await res.json();
      for (const [ip, c] of Object.entries(data)) {
        geoCache.set(ip, c);
      }
    }
  }
  const out: Record<string, Country> = {};
  for (const ip of ips) {
    out[ip] = geoCache.get(ip) ?? { iso: '', name: 'Unknown' };
  }
  return out;
}

export async function fetchTunnels(): Promise<TunnelsResponse> {
  const res = await fetch('/api/tunnels');
  if (!res.ok) throw new Error(`Tunnels HTTP ${res.status}`);
  return res.json();
}

export async function fetchSwitchStatus(): Promise<SwitchStatus> {
  const res = await fetch('/api/tunnels/switch');
  if (!res.ok) throw new Error(`Switch status HTTP ${res.status}`);
  return res.json();
}

export async function switchTunnel(iface: string): Promise<SwitchStatus> {
  const res = await fetch('/api/tunnels/switch', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ iface })
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `Switch HTTP ${res.status}`);
  return data;
}
