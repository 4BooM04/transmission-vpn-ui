export interface Country {
  iso: string;
  name: string;
}

export interface VpnStatus {
  verdict: 'SAFE' | 'WARNING' | 'LEAK_RISK';
  reasons: string[];
  uid: number;
  gid: number;
  routingTable: string;
  interface: string;
  tunnelIp: string;
  killswitchActive: boolean;
  bindAddressIpv4: string;
  bindMatchesTunnel: boolean;
  wgEndpoint: string;
  wgEndpointCountry: Country;
  handshakeAgeSec: number;
  wgRxBytes: number;
  wgTxBytes: number;
  exposedIp: string;
  exposedCountry: Country;
  wanIp: string;
  wanCountry: Country;
  ipMatchesWan: boolean;
  probeError?: string;
  checkedAt: string;
}

export interface DiskStats {
  path: string;
  totalBytes: number;
  freeBytes: number;
  usedBytes: number;
  usedPercent: number;
  error?: string;
}

export interface DirNode {
  name: string;
  path: string;
  relPath: string;
  children?: DirNode[];
}

export interface DirectoriesResponse {
  root: DirNode;
  createdPath?: string;
}

export interface PeerInfo {
  address: string;
  port: number;
  clientName: string;
  flagStr: string;
  isEncrypted: boolean;
  isUTP: boolean;
  progress: number;
  rateToClient: number;
  rateToPeer: number;
}

export interface TorrentFile {
  name: string;
  length: number;
  bytesCompleted: number;
}

export interface TorrentFileStat {
  wanted: boolean;
  priority: number; // -1 low, 0 normal, 1 high
}

export interface TrackerStat {
  announce: string;
  tier: number;
  lastAnnounceSucceeded: boolean;
  lastAnnounceResult: string;
  seederCount: number;
  leecherCount: number;
  downloadCount: number;
}

export interface Torrent {
  id: number;
  name: string;
  status: number;
  queuePosition: number;
  percentDone: number;
  totalSize: number;
  sizeWhenDone: number;
  leftUntilDone: number;
  rateDownload: number;
  rateUpload: number;
  eta: number;
  uploadRatio: number;
  addedDate: number;
  doneDate: number;
  downloadDir: string;
  error: number;
  errorString: string;
  hashString: string;
  peersConnected: number;
  peersGettingFromUs: number;
  peersSendingToUs: number;
  uploadedEver: number;
  downloadedEver: number;
  peers?: PeerInfo[];
  files?: TorrentFile[];
  fileStats?: TorrentFileStat[];
  trackerStats?: TrackerStat[];
}

export interface SessionStats {
  downloadSpeed: number;
  uploadSpeed: number;
  activeTorrentCount: number;
  pausedTorrentCount: number;
  torrentCount: number;
}

export interface SessionInfo {
  'alt-speed-enabled': boolean;
  'alt-speed-down': number;
  'alt-speed-up': number;
  'speed-limit-down-enabled': boolean;
  'speed-limit-down': number;
  'speed-limit-up-enabled': boolean;
  'speed-limit-up': number;
  'peer-limit-per-torrent': number;
  'peer-limit-global': number;
  'download-queue-enabled': boolean;
  'download-queue-size': number;
  'queue-stalled-enabled': boolean;
  'queue-stalled-minutes': number;
  'seedRatioLimited': boolean;
  'seedRatioLimit': number;
  'idle-seeding-limit-enabled': boolean;
  'idle-seeding-limit': number;
  'download-dir': string;
  'start-added-torrents': boolean;
  version: string;
}

export interface Tunnel {
  iface: string;
  label: string;
  enabled: boolean;
  up: boolean;
  active: boolean;
  ip: string;
  endpoint: string;
  endpointCountry: Country;
  handshakeAgeSec: number;
}

export interface SwitchStatus {
  state: 'idle' | 'running' | 'done' | 'failed';
  target: string;
  lines: string[];
  error?: string;
  startedAt: string;
  finishedAt: string;
}

export interface TunnelsResponse {
  tunnels: Tunnel[];
  active: string;
  switch: SwitchStatus;
}
