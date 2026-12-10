import test from "node:test";
import assert from "node:assert/strict";
import { quotaGroups, quotaResetLabel } from "./antigravity-quota.mjs";
import { formatMessage } from "./message-catalog.mjs";

test("quota preserves model groups and distinguishes zero, unknown and clamped remaining", () => {
  const groups = quotaGroups({ groups: [
    { name: "Gemini", buckets: [{ window: "5h", remaining_fraction: 0 }, {window:"weekly"}] },
    { name: "Claude", buckets: [{ window: "weekly", remaining_fraction: 0.825, reset_time: "2030-01-01T00:00:00Z" },{remaining_fraction: 1.1}] },
  ]});
  assert.equal(groups.length, 2);
  assert.equal(groups[0].buckets[0].remaining, 0);
  assert.equal(groups[0].buckets[1].remaining, null);
  assert.equal(groups[1].buckets[0].remaining, 83);
  assert.equal(groups[1].buckets[0].window, "7d");
  assert.equal(groups[1].buckets[0].reset, Date.parse("2030-01-01T00:00:00Z"));
  assert.equal(groups[1].buckets[1].remaining, 100);
  assert.deepEqual(quotaGroups({groups:null}), []);
});

test("expired resets require a new reading and never promise a refill", () => {
  const now = Date.parse("2030-01-01T00:00:00Z");
  assert.equal(quotaResetLabel(now,now,formatMessage), "等待更新");
  assert.equal(quotaResetLabel(null,now,formatMessage), "重置时间未知");
  assert.equal(quotaResetLabel(now+61*60000,now,formatMessage), "1 小时 1 分钟后重置");
  assert.equal(quotaResetLabel(now+1500*60000,now,formatMessage), "1 天 1 小时后重置");
});
