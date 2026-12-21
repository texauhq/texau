// TX.when(d, false) in the prototype core.js: "Today", "Yesterday" or "4 Dec".
export function shortDate(
  value: string | number | Date,
  now = new Date()
): string {
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) {
    return '';
  }
  if (d.toDateString() === now.toDateString()) {
    return 'Today';
  }
  if (
    d.toDateString() === new Date(now.getTime() - 86_400_000).toDateString()
  ) {
    return 'Yesterday';
  }
  return `${d.getDate()} ${d.toLocaleString('en-US', { month: 'short' })}`;
}

// TX.when(d) in the prototype core.js: "Today 10:42", "Yesterday 09:05" or "14 Nov 10:42".
export function when(value: string | number | Date, now = new Date()): string {
  const day = shortDate(value, now);
  return day ? `${day} ${new Date(value).toTimeString().slice(0, 5)}` : '';
}
