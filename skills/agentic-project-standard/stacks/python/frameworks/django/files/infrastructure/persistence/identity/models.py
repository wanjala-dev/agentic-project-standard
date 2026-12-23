from django.contrib.auth.models import AbstractUser


class User(AbstractUser):
    """The custom user model, in place from the first migration (django RULES.md §2).

    Add fields here as you need them. Swapping the user model after the first deploy is a painful
    migration; extending this one is an ordinary one.
    """

    class Meta:
        db_table = "identity_user"
