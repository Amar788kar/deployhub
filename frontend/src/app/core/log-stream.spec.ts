import { DeploymentLog, LogEvent } from './models';
import { LogStream, SocketLike } from './log-stream';

class FakeSocket implements SocketLike {
  onopen: ((ev: Event) => unknown) | null = null;
  onmessage: ((ev: MessageEvent<string>) => unknown) | null = null;
  onclose: ((ev: CloseEvent) => unknown) | null = null;
  onerror: ((ev: Event) => unknown) | null = null;
  closedWith: number | undefined;
  constructor(readonly url: string) {}
  open() {
    this.onopen?.(new Event('open'));
  }
  send(ev: LogEvent) {
    this.onmessage?.({ data: JSON.stringify(ev) } as MessageEvent<string>);
  }
  serverClose(code: number) {
    this.onclose?.({ code } as CloseEvent);
  }
  close(code?: number) {
    this.closedWith = code;
  }
}

function log(id: number, line = `line ${id}`): LogEvent {
  const l: DeploymentLog = {
    id,
    deployment_id: 7,
    stream: 'build',
    line,
    created_at: '2026-12-31T10:00:00Z',
  };
  return { type: 'log', log: l };
}

describe('LogStream', () => {
  let sockets: FakeSocket[];
  let stream: LogStream;

  beforeEach(() => {
    vi.useFakeTimers();
    sockets = [];
    stream = new LogStream(7, {
      token: () => 'tok',
      socketFactory: (url) => {
        const s = new FakeSocket(url);
        sockets.push(s);
        return s;
      },
      url: (id, token, after) =>
        `ws://x/deployments/${id}/logs/ws?access_token=${token}&after=${after}`,
      backoff: () => 1000,
    });
  });

  afterEach(() => {
    stream.dispose();
    vi.useRealTimers();
  });

  it('streams lines and goes live on open', () => {
    stream.connect();
    expect(stream.state()).toBe('connecting');
    sockets[0].open();
    expect(stream.state()).toBe('live');
    sockets[0].send(log(1));
    sockets[0].send(log(2));
    expect(stream.lines().map((l) => l.id)).toEqual([1, 2]);
    expect(sockets[0].url).toContain('after=0');
  });

  it('ignores duplicate and older lines', () => {
    stream.connect();
    sockets[0].send(log(1));
    sockets[0].send(log(2));
    sockets[0].send(log(2));
    sockets[0].send(log(1));
    expect(stream.lines().map((l) => l.id)).toEqual([1, 2]);
  });

  it('reconnects after an abnormal close, resuming after the last id', () => {
    stream.connect();
    sockets[0].open();
    sockets[0].send(log(41));
    sockets[0].serverClose(1006);
    expect(stream.state()).toBe('reconnecting');
    expect(sockets.length).toBe(1);
    vi.advanceTimersByTime(1000);
    expect(sockets.length).toBe(2);
    expect(sockets[1].url).toContain('after=41');
    sockets[1].open();
    expect(stream.state()).toBe('live');
    expect(stream.attempt()).toBe(0);
  });

  it('reconnects at once when the server says the client was too slow (1013)', () => {
    stream.connect();
    sockets[0].serverClose(1013);
    vi.advanceTimersByTime(0);
    expect(sockets.length).toBe(2);
  });

  it('stops after the final status event', () => {
    stream.connect();
    sockets[0].open();
    sockets[0].send({ type: 'status', status: 'running', final: true });
    expect(stream.finished()).toBe(true);
    sockets[0].serverClose(1000);
    expect(stream.state()).toBe('closed');
    vi.advanceTimersByTime(60_000);
    expect(sockets.length).toBe(1);
  });

  it('keeps the deployment from status events', () => {
    stream.connect();
    const d = { id: 7, status: 'building' } as never;
    sockets[0].send({ type: 'status', status: 'building', deployment: d });
    expect(stream.deployment()?.status).toBe('building');
    sockets[0].send({ type: 'status', status: 'failed' });
    expect(stream.deployment()?.status).toBe('failed');
  });

  it('does not retry a policy violation (1008)', () => {
    stream.connect();
    sockets[0].serverClose(1008);
    expect(stream.state()).toBe('error');
    vi.advanceTimersByTime(60_000);
    expect(sockets.length).toBe(1);
  });

  it('retry() reconnects now and drops the old socket', () => {
    stream.connect();
    sockets[0].serverClose(1006);
    stream.retry();
    expect(sockets.length).toBe(2);
    vi.advanceTimersByTime(60_000);
    expect(sockets.length).toBe(2);
  });

  it('dispose() closes the socket and cancels reconnects', () => {
    stream.connect();
    sockets[0].open();
    stream.dispose();
    expect(sockets[0].closedWith).toBe(1000);
    vi.advanceTimersByTime(60_000);
    expect(sockets.length).toBe(1);
  });

  it('caps the number of kept lines', () => {
    const small = new LogStream(7, {
      token: () => 'tok',
      socketFactory: (url) => {
        const s = new FakeSocket(url);
        sockets.push(s);
        return s;
      },
      url: () => 'ws://x',
      maxLines: 3,
    });
    small.connect();
    const s = sockets.at(-1)!;
    for (let i = 1; i <= 5; i++) s.send(log(i));
    expect(small.lines().map((l) => l.id)).toEqual([3, 4, 5]);
    small.dispose();
  });

  it('reports an error without a token', () => {
    const anon = new LogStream(7, { token: () => null, socketFactory: () => new FakeSocket('') });
    anon.connect();
    expect(anon.state()).toBe('error');
  });
});
