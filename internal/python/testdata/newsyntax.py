lazy import os
lazy from sys import (
    argv,
)

def make[T = int, *Ts = *tuple[int], **P = [int]](value: T) -> T:
    return value

class Box[T = int]:
    value: T

type Pair[T = int] = tuple[T, T]

def coalesce(values, default):
    return [value ?? default for value in values]

class Defaults:
    y = None ?? 1
    def set(self, v):
        self.x = v ?? self.y
