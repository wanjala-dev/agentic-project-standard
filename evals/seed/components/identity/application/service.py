"""Identity's front door: other modules call these functions."""

from components.identity.application import providers
from components.identity.application.queries import UserView


def get_user(user_id: str) -> UserView | None:
    user = providers.user_reader().load(user_id)
    return None if user is None else UserView(id=user.id, display_name=user.display_name)
