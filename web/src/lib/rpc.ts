import type { SessionInfo, SessionStats, Torrent } from './types';

let sessionId = '';

const LIST_FIELDS = [
  'id', 'name', 'status', 'queuePosition', 'percentDone', 'totalSize', 'sizeWhenDone',
  'leftUntilDone', 'rateDownload', 'rateUpload', 'eta', 'uploadRatio',
  'addedDate', 'doneDate', 'downloadDir', 'error', 'errorString',
  'hashString', 'peersConnected', 'peersGettingFromUs', 'peersSendingToUs',
  'uploadedEver', 'downloadedEver'
];

const DETAIL_FIELDS = [
  ...LIST_FIELDS,
  'peers', 'files', 'fileStats', 'trackerStats'
];

const SESSION_FIELDS = [
  'alt-speed-enabled',
  'alt-speed-down',
  'alt-speed-up',
  'speed-limit-down-enabled',
  'speed-limit-down',
  'speed-limit-up-enabled',
  'speed-limit-up',
  'peer-limit-per-torrent',
  'peer-limit-global',
  'download-queue-enabled',
  'download-queue-size',
  'queue-stalled-enabled',
  'queue-stalled-minutes',
  'seedRatioLimited',
  'seedRatioLimit',
  'idle-seeding-limit-enabled',
  'idle-seeding-limit',
  'download-dir',
  'start-added-torrents',
  'version'
];

export async function rpcCall<T = Record<string, unknown>>(
  method: string,
  args: Record<string, unknown> = {}
): Promise<T> {
  const exec = async () =>
    fetch('/transmission/rpc', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        ...(sessionId ? { 'X-Transmission-Session-Id': sessionId } : {})
      },
      body: JSON.stringify({ method, arguments: args })
    });

  let res = await exec();
  if (res.status === 409) {
    sessionId = res.headers.get('X-Transmission-Session-Id') ?? '';
    res = await exec();
  }
  if (!res.ok) {
    throw new Error(`RPC HTTP ${res.status}`);
  }
  const data = await res.json();
  if (data.result !== 'success') {
    throw new Error(data.result || 'RPC error');
  }
  return data.arguments as T;
}

export async function fetchTorrents(): Promise<Torrent[]> {
  const res = await rpcCall<{ torrents: Torrent[] }>('torrent-get', { fields: LIST_FIELDS });
  return res.torrents;
}

export async function fetchTorrentDetail(id: number): Promise<Torrent | null> {
  const res = await rpcCall<{ torrents: Torrent[] }>('torrent-get', {
    ids: [id],
    fields: DETAIL_FIELDS
  });
  return res.torrents[0] ?? null;
}

export async function fetchSessionStats(): Promise<SessionStats> {
  return rpcCall<SessionStats>('session-stats');
}

export async function fetchSessionInfo(): Promise<SessionInfo> {
  return rpcCall<SessionInfo>('session-get', {
    fields: SESSION_FIELDS
  });
}

export async function updateSessionSettings(settings: Partial<SessionInfo>): Promise<void> {
  await rpcCall('session-set', settings as Record<string, unknown>);
}

export async function setAltSpeed(enabled: boolean): Promise<void> {
  await rpcCall('session-set', { 'alt-speed-enabled': enabled });
}

export async function torrentAction(
  action: 'torrent-start' | 'torrent-stop' | 'torrent-verify' | 'torrent-reannounce',
  ids: number[]
): Promise<void> {
  await rpcCall(action, { ids });
}

export async function setQueuePosition(id: number, queuePosition: number): Promise<void> {
  await rpcCall('torrent-set', { ids: [id], queuePosition });
}

export async function queueMove(
  action: 'queue-move-top' | 'queue-move-up' | 'queue-move-down' | 'queue-move-bottom',
  ids: number[]
): Promise<void> {
  await rpcCall(action, { ids });
}

export async function removeTorrents(ids: number[], deleteLocalData: boolean): Promise<void> {
  await rpcCall('torrent-remove', { ids, 'delete-local-data': deleteLocalData });
}

export async function addTorrentMagnet(
  filename: string,
  downloadDir?: string,
  paused = false
): Promise<void> {
  await rpcCall('torrent-add', {
    filename,
    ...(downloadDir ? { 'download-dir': downloadDir } : {}),
    paused
  });
}

export async function addTorrentFile(
  metainfoBase64: string,
  downloadDir?: string,
  paused = false
): Promise<void> {
  await rpcCall('torrent-add', {
    metainfo: metainfoBase64,
    ...(downloadDir ? { 'download-dir': downloadDir } : {}),
    paused
  });
}

export async function setFileWanted(id: number, fileIndices: number[], wanted: boolean): Promise<void> {
  await rpcCall('torrent-set', {
    ids: [id],
    [wanted ? 'files-wanted' : 'files-unwanted']: fileIndices
  });
}

export async function setFilePriority(
  id: number,
  fileIndices: number[],
  priority: -1 | 0 | 1
): Promise<void> {
  const key = priority === 1 ? 'priority-high' : priority === -1 ? 'priority-low' : 'priority-normal';
  await rpcCall('torrent-set', {
    ids: [id],
    [key]: fileIndices
  });
}
