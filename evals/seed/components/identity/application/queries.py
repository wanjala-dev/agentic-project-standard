"""Read models identity exposes to other modules."""

from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class UserView:
    id: str
    display_name: str
