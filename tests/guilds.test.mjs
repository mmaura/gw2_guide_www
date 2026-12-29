import assert from "node:assert/strict";
import { test } from "node:test";
import { createGuilds } from "../src/lib/guilds.js";

test("name and tag of a guild, with fallback", async () => {
  let response = () => new Response(JSON.stringify({ name: "<b>Les Uns</b>", tag: "UN" }));
  const calls = [];
  const g = createGuilds({ fetch: async (url, options) => { calls.push([url, options]); return response(); } });
  assert.equal(await g.name("AB/../C"), "<b>Les Uns</b> [UN]");
  assert.equal(await g.name("AB/../C"), "<b>Les Uns</b> [UN]");
  assert.equal(calls.length, 1, "kept while the page lasts");
  assert.equal(calls[0][0], "https://api.guildwars2.com/v2/guild/AB%2F..%2FC");
  assert.equal(calls[0][1].headers, undefined, "without a key");
  for (const outage of [() => new Response("{}", { status: 404 }), () => new Response("[]"), () => new Response("x"), () => { throw new TypeError(); }]) {
    response = outage;
    assert.equal(await g.name("D"), null);
  }
  response = () => new Response(JSON.stringify({ name: "Deux" }));
  assert.equal(await g.name("D"), "Deux", "asked again after a failure");
  assert.match(g.fallback("01234567-89AB"), /^Guilde 01234567…/);
});
