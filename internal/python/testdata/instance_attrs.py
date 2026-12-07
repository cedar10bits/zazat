class C:
    def __init__(self):
        # Payload documentation.
        self.payload: list[int] = [
            1,
        ]
        self.typed: int
        self.a, (self.a, *self.rest) = data
        local = self.chained = 1
        self.left = self.right = 2
        [self.item, ignored] = data
        self.late = 0
        self.value = 0
        self.Inner = 0
        self.alias = 0
        self.__private = 0
        self._ = 0
        self.payload.nested = 0
        self[0] = 0
        other.attr = 0
        self.augmented += 1
        if ready:
            self.conditional = 1
        elif retry:
            self.retry = 1
        else:
            self.fallback = 1
        for self.loop_target in data:
            self.loop = 1
        while ready:
            self.running = 1
        with resource() as self.context_target:
            self.context = 1
        try:
            self.attempt = 1
        except Exception:
            self.recovered = 1
        finally:
            self.cleanup = 1
        match data:
            case _:
                self.matched = 1

        def closure():
            self.closed_over = 0

        class Local:
            def method(self):
                self.local_class = 0

    def reset(self):
        self.payload: str = ""

    if enabled:
        late: int

        async def configure(self):
            self.configured = 1

    @classmethod
    def from_data(cls):
        cls.ignored = 0
        self.literal_receiver = 1

    @property
    def value(self):
        return self._value

    @value.setter
    def value(self, v):
        self._value = v

    class Inner:
        def method(self):
            self.payload = 1

    type alias[T] = list[T]


def f(self):
    self.module_function = 0

    class Local:
        def method(self):
            self.module_local_class = 0


class _:
    def method(self):
        self.anonymous = 0

    class Inner:
        def method(self):
            self.anonymous_nested = 0
