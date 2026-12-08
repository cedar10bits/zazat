#!/usr/bin/env node
import defer * as deferred from "./deferred.mjs";
import source wasm from "./app.wasm";
export { default as data } from "./data.json" with { type: "json" };

using q = open();
await using r = await open();
for (using resource of resources) {}

export class Latest {
  accessor value = 1;
  static accessor limit = () => 1;
  "constructor"() {}
  plain = function () {};
  generator = function* () {};
  wrapped = (() => 1);
}

const wrapped = (() => 1);
const x = 1;
export { "x" as renamed };
