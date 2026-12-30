import { Entry as HistoryEntry } from '../../../../bindings/github.com/olinone/pendulum/internal/history/models';
import { formatEntryTime, groupHistoryByDate } from './history-groups';

describe('history-groups', () => {
  const now = new Date(2026, 11, 30, 15, 30, 0); // Dec 30, 2026 15:30 local

  it('groups entries into today, yesterday, this week, this month, and older omitting empty groups', () => {
    const entries = [
      new HistoryEntry({ id: 't1', timestamp: new Date(2026, 11, 30, 12, 5, 9).toISOString() }),
      new HistoryEntry({ id: 'y1', timestamp: new Date(2026, 11, 29, 9, 0, 0).toISOString() }),
      new HistoryEntry({ id: 'w1', timestamp: new Date(2026, 11, 26, 18, 15, 0).toISOString() }),
      new HistoryEntry({ id: 'm1', timestamp: new Date(2026, 11, 5, 8, 30, 0).toISOString() }),
      new HistoryEntry({ id: 'o1', timestamp: new Date(2026, 10, 1, 14, 0, 0).toISOString() }),
    ];

    const groups = groupHistoryByDate(entries, now);
    expect(groups.map((g) => g.label)).toEqual([
      'Today',
      'Yesterday',
      'This week',
      'This month',
      'Older',
    ]);
    expect(groups.map((g) => g.entries.map((e) => e.id))).toEqual([
      ['t1'],
      ['y1'],
      ['w1'],
      ['m1'],
      ['o1'],
    ]);

    const onlyToday = groupHistoryByDate([entries[0]], now);
    expect(onlyToday.map((g) => g.label)).toEqual(['Today']);
  });

  it('formats timestamps concisely per bucket', () => {
    const todayTs = new Date(2026, 11, 30, 12, 5, 9).toISOString();
    const weekTs = new Date(2026, 11, 26, 18, 15, 0).toISOString();
    const olderTs = new Date(2026, 10, 1, 14, 3, 0).toISOString();

    expect(formatEntryTime(todayTs, 'today')).toBe('12:05:09');
    expect(formatEntryTime(weekTs, 'this-week')).toBe('Dec 26, 18:15');
    expect(formatEntryTime(olderTs, 'older')).toBe('2026-11-01 14:03');
    expect(formatEntryTime('', 'older')).toBe('—');
  });
});
