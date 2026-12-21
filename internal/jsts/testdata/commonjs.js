function Foo() {}
function local() {}
exports.add = function (a, b) {
  return a + b;
};
module.exports.count = 1;
exports.alias = local;
module.exports = {
  local,
  method(x) { return x; },
  arrow: x => x,
  get value() { return 1; },
  set value(x) {},
  number: 2,
};
Foo.prototype.run = function () {};
Foo.prototype.ready = true;
Foo.prototype = {
  reset() {},
  state: 0,
};
Foo.create = () => new Foo();
Foo.Child = class {
  work() {}
};
module.exports = function named() {};
module.exports = class Named {
  method() {}
};
