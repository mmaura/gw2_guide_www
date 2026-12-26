// Completion rule of the achievement counters in the guide pages.

// "ids": achievements of one counter. "done": set of finished ids, missing without a key.
// Nothing to finish or missing data is never "all done".
export const allAchievementsDone = (ids, done) => !!done && !!ids?.length && ids.every((id) => done.has(id));
