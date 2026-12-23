from dataclasses import dataclass


@dataclass(frozen=True)
class User:
    """A user as the rest of the system sees it: plain data, no ORM."""

    id: int
    username: str
    email: str
    is_active: bool
