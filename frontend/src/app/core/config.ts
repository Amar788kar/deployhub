/**
 * Every API call goes through /api. In development the Angular dev server
 * proxies it to the Go API (proxy.conf.json); in production the reverse proxy
 * serving the frontend does the same.
 */
export const API_BASE = '/api';

/** Builds the WebSocket URL of a deployment's log stream. */
export function logsSocketUrl(
  deploymentId: number,
  token: string,
  after: number,
  loc: Location = location,
): string {
  const scheme = loc.protocol === 'https:' ? 'wss:' : 'ws:';
  const q = new URLSearchParams({ access_token: token, after: String(after) });
  return `${scheme}//${loc.host}${API_BASE}/deployments/${deploymentId}/logs/ws?${q}`;
}
