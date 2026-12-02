__all__ = ["public_func", "Exported"]
__all__ += ("CONST",)


def public_func():
    pass


def other_func():
    pass


def _private():
    pass


class Exported:
    def method(self):
        pass

    def _hidden(self):
        pass


class NotListed:
    pass


CONST = 1
OTHER = 2
