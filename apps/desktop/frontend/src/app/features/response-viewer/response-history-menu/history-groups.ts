import type { Entry as HistoryEntry } from '../../../../bindings/github.com/olinone/pendulum/internal/history/models';

export type HistoryDateBucket = 'today' | 'yesterday' | 'this-week' | 'this-month' | 'older';

export interface HistoryDateGroup {
  bucket: HistoryDateBucket;
  label: string;
  entries: HistoryEntry[];
}

const BUCKET_ORDER: { bucket: HistoryDateBucket; label: string }[] = [
  { bucket: 'today', label: 'Today' },
  { bucket: 'yesterday', label: 'Yesterday' },
  { bucket: 'this-week', label: 'This week' },
  { bucket: 'this-month', label: 'This month' },
  { bucket: 'older', label: 'Older' },
];

function parseTimestamp(ts: unknown): Date | null {
  if (!ts) {
    return null;
  }
  const d = new Date(String(ts));
  return Number.isNaN(d.getTime()) ? null : d;
}

export function classifyHistoryBucket(ts: unknown, now = new Date()): HistoryDateBucket {
  const d = parseTimestamp(ts);
  if (!d) {
    return 'older';
  }
  const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const startOfYesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1).getTime();
  const startOfWeek = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 6).getTime();
  const startOfMonth = new Date(now.getFullYear(), now.getMonth(), 1).getTime();
  const time = d.getTime();

  if (time >= startOfToday) {
    return 'today';
  }
  if (time >= startOfYesterday) {
    return 'yesterday';
  }
  if (time >= startOfWeek) {
    return 'this-week';
  }
  if (time >= startOfMonth) {
    return 'this-month';
  }
  return 'older';
}

export function groupHistoryByDate(
  entries: HistoryEntry[],
  now = new Date(),
): HistoryDateGroup[] {
  const buckets = new Map<HistoryDateBucket, HistoryEntry[]>();
  for (const entry of entries) {
    const bucket = classifyHistoryBucket(entry.timestamp, now);
    const list = buckets.get(bucket);
    if (list) {
      list.push(entry);
    } else {
      buckets.set(bucket, [entry]);
    }
  }
  return BUCKET_ORDER.filter((b) => (buckets.get(b.bucket)?.length ?? 0) > 0).map((b) => ({
    bucket: b.bucket,
    label: b.label,
    entries: buckets.get(b.bucket)!,
  }));
}

function pad2(n: number): string {
  return String(n).padStart(2, '0');
}

const SHORT_MONTHS = [
  'Jan',
  'Feb',
  'Mar',
  'Apr',
  'May',
  'Jun',
  'Jul',
  'Aug',
  'Sep',
  'Oct',
  'Nov',
  'Dec',
];

export function formatEntryTime(ts: unknown, bucket: HistoryDateBucket): string {
  const d = parseTimestamp(ts);
  if (!d) {
    return '—';
  }
  const hh = pad2(d.getHours());
  const mm = pad2(d.getMinutes());
  const ss = pad2(d.getSeconds());
  if (bucket === 'today' || bucket === 'yesterday') {
    return `${hh}:${mm}:${ss}`;
  }
  if (bucket === 'this-week' || bucket === 'this-month') {
    return `${SHORT_MONTHS[d.getMonth()]} ${d.getDate()}, ${hh}:${mm}`;
  }
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${hh}:${mm}`;
}
