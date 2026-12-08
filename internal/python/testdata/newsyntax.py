lazy import os
lazy from sys import (
    argv,
)

def make[T = int, *Ts = *tuple[int], **P = [int]](value: T) -> T:
    return value

class Box[T = int]:
    value: T

type Pair[T = int] = tuple[T, T]
