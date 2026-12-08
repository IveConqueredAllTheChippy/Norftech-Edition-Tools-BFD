class FormatError(ValueError):
    def __init__(self, offset: int, what: str):
        self.offset = offset
        self.what = what
        super().__init__(f"at byte {offset}: {what}")
