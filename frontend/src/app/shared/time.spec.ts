import { summarize } from '../core/api';
import { Deployment, Project } from '../core/models';
import { duration, relativeTime } from './time';
import { RepoPipe, ShaPipe } from './time';

describe('time helpers', () => {
  const t0 = Date.parse('2026-12-31T10:00:00Z');

  it('formats durations', () => {
    expect(duration('2026-12-31T10:00:00Z', '2026-12-31T10:00:48Z')).toBe('48 s');
    expect(duration('2026-12-31T10:00:00Z', '2026-12-31T10:01:12Z')).toBe('1 min 12 s');
    expect(duration('2026-12-31T10:00:00Z', '2026-12-31T12:05:00Z')).toBe('2 h 05 min');
    expect(duration('2026-12-31T10:00:00Z', null, t0 + 5000)).toBe('5 s');
    expect(duration(null, null)).toBe('');
  });

  it('formats relative times in French', () => {
    expect(relativeTime('2026-12-31T10:00:00Z', t0 + 10_000)).toBe("à l'instant");
    expect(relativeTime('2026-12-31T10:00:00Z', t0 + 3 * 60_000).replace(/\s/g, ' ')).toBe(
      'il y a 3 min',
    );
    expect(relativeTime(null)).toBe('');
  });
});

describe('pipes', () => {
  it('shortens SHAs and repository URLs', () => {
    expect(new ShaPipe().transform('0123456789abcdef')).toBe('0123456');
    expect(new RepoPipe().transform('https://github.com/owner/repo.git')).toBe('owner/repo');
  });
});

describe('summarize', () => {
  const project = { id: 1, name: 'api' } as Project;
  const d = (id: number, status: Deployment['status']) => ({ id, status }) as Deployment;

  it('picks the newest deployment and the running one', () => {
    const o = summarize(project, [d(5, 'building'), d(4, 'running'), d(3, 'stopped')]);
    expect(o.latest?.id).toBe(5);
    expect(o.live?.id).toBe(4);
  });

  it('handles a project without deployments', () => {
    expect(summarize(project, [])).toEqual({ project, latest: null, live: null });
  });
});
