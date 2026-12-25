import dayjs from 'dayjs';
import utc from 'dayjs/plugin/utc';

dayjs.extend(utc);

/**
 * Backend timestamps are stored as UTC strings ("YYYY-MM-DD HH:MM:SS" or ISO8601).
 * Render them in the browser's local timezone.
 */
export function formatLocal(value?: string, pattern = 'MM-DD HH:mm'): string {
  if (!value) {
    return '—';
  }
  const parsed = dayjs.utc(value);
  return parsed.isValid() ? parsed.local().format(pattern) : value;
}
