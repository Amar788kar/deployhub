import { Pipe, PipeTransform } from '@angular/core';

const rtf = new Intl.RelativeTimeFormat('fr', { numeric: 'auto', style: 'short' });
const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ['year', 31_536_000],
  ['month', 2_592_000],
  ['week', 604_800],
  ['day', 86_400],
  ['hour', 3_600],
  ['minute', 60],
];

/** "il y a 3 min". Seconds are folded into "à l'instant". */
export function relativeTime(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return '';
  const diff = Math.round((Date.parse(iso) - now) / 1000);
  const abs = Math.abs(diff);
  if (abs < 45) return "à l'instant";
  for (const [unit, secs] of UNITS) {
    if (abs >= secs) return rtf.format(Math.round(diff / secs), unit);
  }
  return rtf.format(Math.round(diff / 60), 'minute');
}

/** "1 min 12 s", "48 s". Running durations use now as the end. */
export function duration(
  start: string | null | undefined,
  end: string | null | undefined,
  now = Date.now(),
): string {
  if (!start) return '';
  const ms = (end ? Date.parse(end) : now) - Date.parse(start);
  if (!Number.isFinite(ms) || ms < 0) return '';
  const s = Math.round(ms / 1000);
  if (s < 60) return `${s} s`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} min ${String(s % 60).padStart(2, '0')} s`;
  return `${Math.floor(m / 60)} h ${String(m % 60).padStart(2, '0')} min`;
}

const dtf = new Intl.DateTimeFormat('fr', { dateStyle: 'medium', timeStyle: 'medium' });

export function absoluteTime(iso: string | null | undefined): string {
  return iso ? dtf.format(new Date(iso)) : '';
}

@Pipe({ name: 'ago' })
export class AgoPipe implements PipeTransform {
  transform(iso: string | null | undefined, now?: number): string {
    return relativeTime(iso, now);
  }
}

@Pipe({ name: 'duration' })
export class DurationPipe implements PipeTransform {
  transform(
    start: string | null | undefined,
    end: string | null | undefined,
    now?: number,
  ): string {
    return duration(start, end, now);
  }
}

@Pipe({ name: 'datetime' })
export class DateTimePipe implements PipeTransform {
  transform(iso: string | null | undefined): string {
    return absoluteTime(iso);
  }
}

@Pipe({ name: 'sha' })
export class ShaPipe implements PipeTransform {
  transform(sha: string | null | undefined): string {
    return sha ? sha.slice(0, 7) : '';
  }
}

/** "https://github.com/owner/repo" -> "owner/repo". */
@Pipe({ name: 'repo' })
export class RepoPipe implements PipeTransform {
  transform(url: string | null | undefined): string {
    return (url ?? '')
      .replace(/^https:\/\/github\.com\//, '')
      .replace(/\.git$/, '')
      .replace(/\/$/, '');
  }
}
