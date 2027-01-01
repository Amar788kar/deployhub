import { computed, signal } from '@angular/core';
import { logsSocketUrl } from './config';
import { Deployment, DeploymentLog, LogEvent } from './models';

export type StreamState = 'connecting' | 'live' | 'reconnecting' | 'closed' | 'error';

/** Minimal WebSocket surface, so tests can pass a fake. */
export interface SocketLike {
  onopen: ((ev: Event) => unknown) | null;
  onmessage: ((ev: MessageEvent<string>) => unknown) | null;
  onclose: ((ev: CloseEvent) => unknown) | null;
  onerror: ((ev: Event) => unknown) | null;
  close(code?: number, reason?: string): void;
}

export type SocketFactory = (url: string) => SocketLike;

export interface LogStreamOptions {
  token: () => string | null;
  socketFactory?: SocketFactory;
  /** Backoff before reconnect attempt n (1-based), in ms. */
  backoff?: (attempt: number) => number;
  maxLines?: number;
  url?: (deploymentId: number, token: string, after: number) => string;
}

const NORMAL_CLOSURE = 1000;
const TRY_AGAIN_LATER = 1013;
const POLICY_VIOLATION = 1008;

/**
 * Follows the log WebSocket of one deployment. It replays history, streams
 * new lines, and reconnects with ?after=<last id> until the server says the
 * deployment is over, so no line is lost or shown twice.
 */
export class LogStream {
  readonly lines = signal<DeploymentLog[]>([]);
  readonly state = signal<StreamState>('connecting');
  readonly deployment = signal<Deployment | null>(null);
  readonly finished = signal(false);
  readonly attempt = signal(0);
  readonly lastId = computed(() => this.lines().at(-1)?.id ?? 0);

  private socket: SocketLike | null = null;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private disposed = false;
  private readonly factory: SocketFactory;
  private readonly backoff: (attempt: number) => number;
  private readonly maxLines: number;
  private readonly url: (id: number, token: string, after: number) => string;

  constructor(
    readonly deploymentId: number,
    private readonly opts: LogStreamOptions,
  ) {
    this.factory = opts.socketFactory ?? ((url) => new WebSocket(url) as unknown as SocketLike);
    this.backoff = opts.backoff ?? ((n) => Math.min(1000 * 2 ** (n - 1), 15000));
    this.maxLines = opts.maxLines ?? 20000;
    this.url = opts.url ?? ((id, token, after) => logsSocketUrl(id, token, after));
  }

  connect(): void {
    if (this.disposed) return;
    const token = this.opts.token();
    if (!token) {
      this.state.set('error');
      return;
    }
    this.state.set(this.attempt() === 0 ? 'connecting' : 'reconnecting');
    const ws = this.factory(this.url(this.deploymentId, token, this.lastId()));
    this.socket = ws;
    ws.onopen = () => {
      if (this.socket !== ws) return;
      this.attempt.set(0);
      this.state.set('live');
    };
    ws.onmessage = (ev) => this.socket === ws && this.handle(ev.data);
    ws.onerror = () => undefined; // onclose follows and decides.
    ws.onclose = (ev) => this.socket === ws && this.closed(ev.code);
  }

  /** Reconnects now, for the "Retry" button. */
  retry(): void {
    clearTimeout(this.timer);
    this.attempt.set(0);
    this.detach();
    this.connect();
  }

  dispose(): void {
    this.disposed = true;
    clearTimeout(this.timer);
    this.detach();
  }

  private detach(): void {
    const ws = this.socket;
    this.socket = null;
    if (ws) {
      ws.onopen = ws.onmessage = ws.onclose = ws.onerror = null;
      ws.close(NORMAL_CLOSURE);
    }
  }

  private handle(data: string): void {
    let ev: LogEvent;
    try {
      ev = JSON.parse(data) as LogEvent;
    } catch {
      return;
    }
    if (ev.type === 'log' && ev.log) {
      const log = ev.log;
      if (log.id <= this.lastId()) return;
      this.lines.update((ls) => {
        const next =
          ls.length >= this.maxLines ? ls.slice(ls.length - this.maxLines + 1) : ls.slice();
        next.push(log);
        return next;
      });
    } else if (ev.type === 'status') {
      if (ev.deployment) this.deployment.set(ev.deployment);
      else if (ev.status) this.deployment.update((d) => (d ? { ...d, status: ev.status! } : d));
      if (ev.final) this.finished.set(true);
    }
  }

  private closed(code: number): void {
    this.socket = null;
    if (this.disposed) return;
    if (this.finished() || code === NORMAL_CLOSURE) {
      this.state.set('closed');
      return;
    }
    if (code === POLICY_VIOLATION) {
      // Origin refused or similar: retrying will not help.
      this.state.set('error');
      return;
    }
    const n = this.attempt() + 1;
    this.attempt.set(n);
    this.state.set('reconnecting');
    const delay = code === TRY_AGAIN_LATER ? 0 : this.backoff(n);
    this.timer = setTimeout(() => this.connect(), delay);
  }
}
