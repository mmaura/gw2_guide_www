import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { absoluteApi } from "../src/lib/historique.js";

const read = (file) => readFileSync(new URL(`../${file}`, import.meta.url), "utf8");

test("the site image allows by default the iframe hosts known by the pages", () => {
  const hosts = JSON.parse(read("src/config.js").match(/HOTES_IFRAME = (\[[^\]]*\])/)[1]);
  assert.equal(read("Containerfile").match(/^ENV IFRAME_HOSTS="([^"]*)"$/m)?.[1], hosts.join(" "));
});

test("a same-origin API gives an absolute address, as the PC program requires", () => {
  assert.equal(absoluteApi("/", "https://gw2.example.org"), "https://gw2.example.org");
  assert.equal(absoluteApi("https://api.example.org/", "https://gw2.example.org"), "https://api.example.org");
});
