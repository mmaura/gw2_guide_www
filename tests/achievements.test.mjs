import assert from "node:assert/strict";
import { test } from "node:test";
import { allAchievementsDone } from "../src/lib/achievements.js";
import { createAccount } from "../src/lib/account.js";

test("all done: only when every id is finished", () => {
  assert.equal(allAchievementsDone([1, 2], new Set([1, 2, 3])), true);
  assert.equal(allAchievementsDone([1, 2], new Set([1])), false);
  assert.equal(allAchievementsDone([1, 2], new Set()), false);
});

test("never all done without key, without achievement or with missing data", () => {
  assert.equal(allAchievementsDone([1], null), false);
  assert.equal(allAchievementsDone([1], undefined), false);
  assert.equal(allAchievementsDone([], new Set([1])), false);
  assert.equal(allAchievementsDone(undefined, new Set([1])), false);
});

test("a repeatable achievement finished once counts, a partial one does not", async () => {
  const key = `${"A".repeat(8)}-${"AAAA-".repeat(3)}${"A".repeat(20)}-${"AAAA-".repeat(3)}${"A".repeat(12)}`;
  const replies = { tokeninfo: { permissions: ["account", "progression"] }, account: { name: "Un.1111" }, "account/achievements": [{ id: 1, done: true }, { id: 2, current: 0, max: 5, done: false, repeated: 2 }, { id: 3, current: 4, max: 5, done: false }] };
  const store = new Map();
  const account = createAccount({
    fetch: async (url) => new Response(JSON.stringify(replies[new URL(url).pathname.slice(4)])),
    backend: () => ({ getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v), removeItem: (k) => store.delete(k), clear: () => store.clear() }),
  });
  await account.save(key);
  assert.equal(allAchievementsDone([1, 2], account.state().achievements.done), true);
  assert.equal(allAchievementsDone([1, 2, 3], account.state().achievements.done), false);
  account.erase();
  assert.equal(allAchievementsDone([1, 2], account.state().achievements?.done), false);
});
