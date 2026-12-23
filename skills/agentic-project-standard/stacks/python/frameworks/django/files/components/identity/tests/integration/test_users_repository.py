"""The ORM adapter against real Postgres: rows come back as domain entities."""

import pytest

from components.identity.application.service import find_active_user
from components.identity.domain.model.user import User
from components.identity.infrastructure.repositories.users import DjangoUsers
from infrastructure.persistence.identity.models import User as UserModel


@pytest.mark.django_db
def test_maps_a_row_to_a_domain_user():
    row = UserModel.objects.create(username="ada", email="ada@example.com")
    assert DjangoUsers().by_username("ada") == User(id=row.pk, username="ada", email="ada@example.com", is_active=True)
    assert DjangoUsers().by_username("nobody") is None


@pytest.mark.django_db
def test_the_service_uses_the_django_adapter_by_default():
    UserModel.objects.create(username="grace", email="grace@example.com", is_active=False)
    assert find_active_user("grace") is None
