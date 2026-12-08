/** @typedef {{value: number}} Options */
/** @callback Handler
 * @param {Options} options
 * @returns {number}
 */

/** @type {number} */
export const value = 1;

/** @satisfies {number} */
const check = 2;

/**
 * @template T
 * @param {T} item
 * @returns {T}
 */
export function identity(item) { return item; }

/** @overload
 * @param {string} input
 * @returns {string}
 */
/** @param {string} input */
function overloaded(input) { return input; }

class Demo {
  /** @private @type {number} */
  visible = 3;
}
