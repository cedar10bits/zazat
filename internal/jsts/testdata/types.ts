/** A user. */
export interface User<T> extends Base, Other<T> {
  name: string;
  age?: number;
  readonly id: string;
  greet(msg: string): void;
  get full(): string;
  (call: number): string;
  new (x: number): User<T>;
  [key: string]: unknown;
  "quoted": number;
  callback: (x: number) => void;
}

interface Internal {}

export type ID = string | number;
type Pair<A, B> = [A, B];
type Shape = {
  kind: string;
  size: number;
};
export type Fn = (a: number) => string;

export enum Color {
  Red,
  Green = 2,
  Blue = "blue",
  Computed = compute(),
  Neg = -1,
}

export const enum Flag { A = 1 << 0, B }

declare enum Ambient { X }

interface Merged { a: string }
interface Merged { b: number }
