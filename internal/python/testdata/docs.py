# Doc for first.
# Second line.
def first():
    pass

# Separated by a blank line.

def second():
    pass


x = 1  # trailing comment
def third():
    pass


def block_owner():
    pass
    # indented trailing comment
def fourth():
    pass


class K:
    # method doc
    @staticmethod
    # between decorator and def
    def m():
        pass

    # attr doc
    attr = 1
