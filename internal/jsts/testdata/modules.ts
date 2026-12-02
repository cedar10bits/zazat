export function over(a: string): string;
export function over(a: number): number;
export function over(a: any): any {
  return a;
}

declare function ambient(x: number): void;
declare const VERSION: string;
declare let mutable: number;

export namespace NS {
  export function inside(): void {}
  const hidden = 1;
  export class InNS {
    m(): void {}
  }
}

declare module "lib" {
  export function fromLib(): void;
}

declare global {
  interface Window {
    custom: string;
  }
}

export const { a, b: bb } = source;
let [x, y] = pair;

for (const item of items) {}
for (let i = 0; i < 1; i++) {}

if (cond) {
  function inBlock() {}
  const blockConst = 1;
}

const typed: Map<string, number> = new Map();
const lit: number = 3;
let declared: string;

class Local {}
function exportedLater() {}
export { exportedLater, Local as Renamed };
export default Local;
export = typed;
export * from "./other";
export { reexported } from "./other";
