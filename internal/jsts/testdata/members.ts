@Component({ selector: "x" })
export class Widget<T> extends Base<T> implements A, B {
  static count = 0;
  private readonly id: number = 1;
  protected name?: string;
  public label: string;
  #secret = 1;
  declare ambient: number;
  handler = (e: Event): void => {};
  [key: string]: unknown;

  constructor(
    public x: number,
    private y?: string,
    readonly z = 1,
    plain: boolean,
  ) {
    super();
  }

  @Input()
  @Other()
  value: string;

  // Handles clicks.
  @HostListener("click")

  onClick(e: Event): void {}

  render(a: string): string;
  render(a: number): string;
  render(a: any): string {
    return "";
  }

  get size(): number {
    return 1;
  }

  set size(v: number) {}

  private helper(): void {}

  protected static async *stream(): AsyncGenerator<number> {}

  override toString(): string {
    return "";
  }

  ["computed"](): void {}
}

export abstract class Shape {
  abstract area(): number;
  protected abstract label: string;
  describe(): string {
    return "";
  }
}

declare class Declared {
  method(): void;
  prop: number;
}
