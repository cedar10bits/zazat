from typing import overload

class S:
    attr: int
    def m(self, x: int) -> str: ...
    @overload
    def o(self) -> None: ...

def f(a: int = ...) -> None: ...
VERSION: str
