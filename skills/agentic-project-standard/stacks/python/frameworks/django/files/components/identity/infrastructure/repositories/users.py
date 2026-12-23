from components.identity.domain.model.user import User
from infrastructure.persistence.identity.models import User as UserModel


class DjangoUsers:
    """The Users port on the Django ORM: maps model rows to domain entities at the boundary."""

    def by_username(self, username: str) -> User | None:
        row = UserModel.objects.filter(username=username).only("id", "username", "email", "is_active").first()
        if row is None:
            return None
        return User(id=row.pk, username=row.username, email=row.email, is_active=row.is_active)
