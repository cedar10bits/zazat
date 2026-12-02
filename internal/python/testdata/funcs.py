"""Module doc."""
import functools


# Adds.
def add(a: int, b: int = 1) -> int:
    return a + b


async def fetch(url, *args, timeout: float = 1.0, **kw) -> list[int]:
    def local():
        pass

    class Local:
        def m(self):
            pass

    value = 1
    return [value]


# Detached comment.

@functools.cache
@decorate(1)
def cached(x):
    return x


def multi(
    a,
    b,  # trailing
):
    pass


def generic[T](x: T) -> T:
    return x


@overload
def ov(a: int) -> int: ...
@overload
def ov(a: str) -> str: ...
def ov(a):
    return a


def _private():
    pass


def __dunder__():
    pass
