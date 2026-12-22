from components.identity.application import service


def test_get_user_returns_a_view() -> None:
    view = service.get_user("u-1")
    assert view is not None
    assert view.display_name == "Ada Lovelace"


def test_get_user_unknown_is_none() -> None:
    assert service.get_user("nope") is None
