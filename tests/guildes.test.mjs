import assert from "node:assert/strict";
import { test } from "node:test";
import { creerGuildes } from "../src/lib/guildes.js";

test("nom et tag d'une guilde, avec repli", async () => {
  let reponse = () => new Response(JSON.stringify({ name: "<b>Les Uns</b>", tag: "UN" }));
  const appels = [];
  const g = creerGuildes({ fetch: async (url, options) => { appels.push([url, options]); return reponse(); } });
  assert.equal(await g.nom("AB/../C"), "<b>Les Uns</b> [UN]");
  assert.equal(await g.nom("AB/../C"), "<b>Les Uns</b> [UN]");
  assert.equal(appels.length, 1, "gardé le temps de la page");
  assert.equal(appels[0][0], "https://api.guildwars2.com/v2/guild/AB%2F..%2FC");
  assert.equal(appels[0][1].headers, undefined, "sans clé");
  for (const panne of [() => new Response("{}", { status: 404 }), () => new Response("[]"), () => new Response("x"), () => { throw new TypeError(); }]) {
    reponse = panne;
    assert.equal(await g.nom("D"), null);
  }
  reponse = () => new Response(JSON.stringify({ name: "Deux" }));
  assert.equal(await g.nom("D"), "Deux", "redemandé après un échec");
  assert.match(g.repli("01234567-89AB"), /^Guilde 01234567…/);
});
