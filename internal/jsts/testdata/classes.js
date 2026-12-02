/**
 * Doc for A.
 */
@decorate
export class A extends Base {
  static count = 0;
  #secret = 1;
  plain;
  handler = () => {};
  fn = function () {};

  constructor(x) {
    super();
    this.x = x;
  }

  @log
  method(a, b) {}

  get value() { return 1; }
  set value(v) {}

  static async *stream() {}

  #hidden() {}

  ["computed"]() {}

  static {
    const z = 1;
  }
}

class B {
  m() {
    class Inner {
      n() {}
    }
  }
}

const Expr = class {
  hidden() {}
};

export default class {
  anon() {}
}
