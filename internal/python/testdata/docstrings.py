def summary():
    """Summary.
    Detail.
    """

def own():
    """
    Summary.
    Detail.
    """

def short():
    """Summary.
    """

def single():
    """Summary."""

def raw():
    # Before.
    r"""Summary.
    Detail.
    """

def formatted():
    f"""Summary.
    Detail.
    """

def binary():
    b"""Summary.
    Detail.
    """

def concat():
    """Summary.
    Detail.""" """
    More.
    """

def paren():
    ("""Summary.
    Detail.
    """)

def trailing():
    """Summary.
    One.
    Two.
    """  # retained

def code():
    """Summary.
    One.
    Two.
    """; pass

def empty():
    """"""

class C:
    """Class.
    Detail.
    """
    x = 1
    """Attribute.
    Detail.
    """
    def method(self):
        """Method.
        Detail.
        """

@decorator
def outer():
    """Outer.
    Detail.
    """
    def local():
        """Local.
        Detail.
        """

def tuple_string():
    """Summary.
    Detail.
    """,

def continued():
    """\
    Summary.
    Detail.
    """

def raw_continued():
    r"""\
    Summary.
    Detail.
    """
