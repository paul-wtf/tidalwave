from __future__ import annotations


class RegistrationDenied(Exception):
    pass


def ensure_allowed(
    email: str | None, email_verified: bool, *, mode: str, allowlist: list[str]
) -> None:
    if mode == "open":
        return
    if email is None or not email_verified:
        raise RegistrationDenied(email)
    if email.lower() not in {entry.lower() for entry in allowlist}:
        raise RegistrationDenied(email)
