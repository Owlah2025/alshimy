/** File sizes and playing times as the admin tables write them: Arabic units, Western digits. */
export function formatBytes(bytes: number): string {
  const units: [number, string][] = [
    [1024 ** 3, "جيجا"],
    [1024 ** 2, "ميجا"],
    [1024, "كيلو"],
  ];
  for (const [size, unit] of units) {
    if (bytes >= size) return `${Number((bytes / size).toFixed(1))} ${unit}`;
  }
  return `${bytes} بايت`;
}

/** 183 → «3:03», 3723 → «1:02:03». */
export function formatDuration(seconds: number): string {
  const two = (value: number) => String(value).padStart(2, "0");
  const whole = Math.max(0, Math.round(seconds));
  const hours = Math.floor(whole / 3600);
  const minutes = Math.floor((whole % 3600) / 60);
  return hours > 0 ? `${hours}:${two(minutes)}:${two(whole % 60)}` : `${minutes}:${two(whole % 60)}`;
}
