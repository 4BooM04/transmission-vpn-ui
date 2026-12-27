export function formatBytes(bytes: number, decimals = 1): string {
  if (!bytes || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  const val = bytes / Math.pow(1024, i);
  return `${val.toFixed(i === 0 ? 0 : decimals)} ${units[i]}`;
}

export function formatSpeed(bytesPerSec: number): string {
  if (!bytesPerSec || bytesPerSec <= 0) return '0 B/s';
  return `${formatBytes(bytesPerSec)}/s`;
}

export function formatEta(sec: number): string {
  if (sec < 0) return '∞';
  if (sec === 0) return 'Done';
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  const s = sec % 60;
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m ${s}s`;
  return `${s}s`;
}

export function formatStatus(status: number): { label: string; tone: string } {
  switch (status) {
    case 0: return { label: 'Paused', tone: 'muted' };
    case 1: return { label: 'Queued Check', tone: 'info' };
    case 2: return { label: 'Checking', tone: 'info' };
    case 3: return { label: 'Queued', tone: 'info' };
    case 4: return { label: 'Downloading', tone: 'accent' };
    case 5: return { label: 'Queued Seed', tone: 'ok' };
    case 6: return { label: 'Seeding', tone: 'ok' };
    default: return { label: 'Unknown', tone: 'muted' };
  }
}

export function countryFlag(iso: string): string {
  if (!iso || iso.length !== 2) return '🌐';
  const upper = iso.toUpperCase();
  const codePoints = [...upper].map((c) => 0x1f1e6 + c.charCodeAt(0) - 65);
  return String.fromCodePoint(...codePoints);
}

export function formatAge(sec: number): string {
  if (sec < 0) return 'never';
  if (sec < 60) return `${sec}s ago`;
  if (sec < 3600) return `${Math.floor(sec / 60)}m ${sec % 60}s ago`;
  return `${Math.floor(sec / 3600)}h ago`;
}
