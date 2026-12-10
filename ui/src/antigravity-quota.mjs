import { formatMessage } from "./message-catalog.mjs";

// Keep unknown or expired readings unknown; never turn a missing limit into 100%.
export function quotaGroups(payload) {
  return (Array.isArray(payload?.groups) ? payload.groups : []).filter(group => group && typeof group === "object").map((group, index) => ({
    name: typeof group.name === "string" && group.name || `模型组 ${index + 1}`,
    buckets: (Array.isArray(group.buckets) ? group.buckets : []).filter(bucket => bucket && typeof bucket === "object").map((bucket, bucketIndex) => {
      const fraction = bucket.remaining_fraction;
      const reset = typeof bucket.reset_time === "number"
        ? bucket.reset_time * (bucket.reset_time < 1e12 ? 1000 : 1)
        : Date.parse(bucket.reset_time);
      return {
        key: `${bucket.window || "limit"}-${bucketIndex}`,
        window: bucket.window === "weekly" ? "7d" : bucket.window === "daily" ? "24h" : typeof bucket.window === "string" ? bucket.window : "额度",
        remaining: typeof fraction === "number" && Number.isFinite(fraction) ? Math.round(Math.max(0, Math.min(1, fraction)) * 100) : null,
        reset: Number.isFinite(reset) ? reset : null,
      };
    }),
  })).filter(group => group.buckets.length);
}

export function quotaResetLabel(reset, now, tr = formatMessage) {
  if (!reset) return tr("重置时间未知");
  const minutes = Math.ceil((reset - now) / 60000);
  if (minutes <= 0) return tr("等待更新");
  const days = Math.floor(minutes / 1440);
  const hours = Math.floor(minutes % 1440 / 60);
  const mins = minutes % 60;
  if (days) return tr("{0} 天 {1} 小时后重置", days, hours);
  if (hours) return tr("{0} 小时 {1} 分钟后重置", hours, mins);
  return tr("{0} 分钟后重置", mins);
}
