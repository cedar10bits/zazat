// Adds numbers.
export function add(a, b = 1) {
  return a + b;
}

function* gen() {}

async function load(url) {
  function inner() {}
  const local = 1;
  return local;
}

export const arrow = async (x) => x * 2, NUM = 42;
const expr = function named() {};
const genExpr = function* () {};
let counter = 0, other;
var legacy = "x";

export const { a, b: renamed, ...rest } = obj;
const [first, , third = 3] = list;

const STR = 'single';
const TPL = `plain`;
const TPL_SUB = `x${y}`;
const RE = /ab+c/g;
const NEG = -1;
const BIG = 10n;
const NIL = null;
const UNDEF = undefined;
const OBJ = {
  a: 1,
};
const CALL = make();

for (let i = 0; i < 3; i++) {}
if (ready) {
  const inIf = 1;
}

/* helper doc */
function helper() {}
export { helper as aliased };
export default load;
export { remote } from "./remote.js";
module.exports = { other };
