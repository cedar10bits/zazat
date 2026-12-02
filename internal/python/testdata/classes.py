class Base:
    pass


class C(Base, metaclass=Meta):
    """Doc."""

    # Count doc.
    count: int = 0
    name = "c"
    MAX: Final = 5
    untyped: str
    _hidden = 1

    if DEBUG:
        debug = True

    def __init__(self, x):
        self.x = x

    def method(self) -> None:
        pass

    async def amethod(self):
        pass

    @staticmethod
    def static(a):
        pass

    @classmethod
    def create(cls):
        pass

    @property
    def value(self) -> int:
        return 1

    @value.setter
    def value(self, v):
        pass

    @functools.cached_property
    def cached(self):
        return 1

    def _private(self):
        pass

    class Inner:
        """Nested."""

        flag = False

        def inner_method(self):
            pass


def factory():
    class Hidden:
        def m(self):
            pass

    return Hidden


class Empty(Exception): pass
