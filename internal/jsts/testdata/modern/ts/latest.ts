/** Decorated class. */
@(decorate())
export class Variance<in out T> {
  static [key: string]: unknown;
  accessor value!: T;

  constructor(x: T);
  constructor(public x: T) {}

  // Method docs.
  @first

  @second
  // Between the decorator and member.
  method(
    arg: T,
  ): void {}
}

using q = open();
await using r = await open();
for (await using resource of resources) {}

type Mapped = {
  [K in keyof Source]: Source[K];
};
type Template = `one
two`;
export type { Mapped };
export type * as Types from "./types.js";

class _ { hidden() {} }
export default class { hidden() {} }
