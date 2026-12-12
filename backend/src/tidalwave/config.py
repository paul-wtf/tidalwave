import logging
import re
from typing import Annotated, Literal

from pydantic import Field, field_validator, model_validator
from pydantic_settings import BaseSettings, NoDecode, SettingsConfigDict

log = logging.getLogger(__name__)

_EMAIL = re.compile(r"[^@\s]+@[^@\s]+\.[^@\s]+")


def valid_email(value: str) -> bool:
    return len(value) <= 254 and _EMAIL.fullmatch(value) is not None


class Settings(BaseSettings):
    """Runtime configuration from env vars prefixed with `TIDALWAVE_`."""

    model_config = SettingsConfigDict(
        env_prefix="TIDALWAVE_",
        case_sensitive=False,
        populate_by_name=True,
        env_file=".env",
        env_file_encoding="utf-8",
        extra="ignore",
    )

    database_url: str = "postgresql+asyncpg://tidalwave:tidalwave@localhost:5432/tidalwave"

    # Public base URL, used to build the Tidal redirect URI.
    public_base_url: str = "http://localhost:8080"

    tidal_client_id: str = ""
    tidal_client_secret: str = ""
    tidal_auth_url: str = "https://login.tidal.com/authorize"
    tidal_token_url: str = "https://auth.tidal.com/v1/oauth2/token"
    tidal_api_url: str = "https://openapi.tidal.com/v2"

    # Where the backend fetches the frontend's index.html to serve /s/<token>
    # with link-preview tags. Empty: /s/<token> answers with a small page that
    # carries the tags and forwards to /?share=<token>.
    frontend_url: str = ""

    # Base URL of a linkhop instance. When set, the frontend offers a link that
    # searches an item on every streaming service at once.
    linkhop_url: str = ""

    # Track lengths, covers, genres and release years are looked up here. The
    # budget is the number of requests per kind of lookup in one enrichment run (for
    # release years: albums). MusicBrainz allows one request per second, so the
    # budget bounds how long a run takes. 0 turns the lookups off.
    musicbrainz_url: str = "https://musicbrainz.org/ws/2"
    musicbrainz_budget: int = Field(default=20, ge=0)

    # Fallback for track lengths and covers that MusicBrainz does not know:
    # at most this many items per kind of lookup in one enrichment run. 0 turns it off.
    deezer_url: str = "https://api.deezer.com"
    deezer_budget: int = Field(default=50, ge=0)

    # Largest history file a user may upload. The Ingress in front of the
    # backend has to let bodies of this size through.
    import_max_bytes: int = Field(default=100 * 1024 * 1024, ge=1)
    # Where uploads wait while they are imported. Empty: the system temp dir.
    import_dir: str = ""

    registration_mode: Literal["open", "allowlist"] = "allowlist"
    registration_allowlist: Annotated[list[str], NoDecode] = Field(default_factory=list)
    # Entries of the allowlist that are not email addresses, such as Last.fm
    # names from before sign-in moved to Tidal. They match nobody.
    ignored_allowlist: list[str] = Field(default_factory=list, exclude=True)

    # Secret used to sign the session cookie. MUST be overridden in production.
    session_secret: str = "dev-insecure-change-me"

    log_level: str = "INFO"

    @field_validator("registration_allowlist", mode="before")
    @classmethod
    def _split_csv(cls, v: object) -> object:
        if isinstance(v, str):
            return [s.strip() for s in v.split(",") if s.strip()]
        return v

    @model_validator(mode="after")
    def _only_emails(self) -> "Settings":
        kept: list[str] = []
        ignored: list[str] = []
        for value in self.registration_allowlist:
            (kept if valid_email(value) else ignored).append(value)
        for value in ignored:
            log.warning("ignoring allowlist entry %r: not an email address", value)
        self.registration_allowlist, self.ignored_allowlist = kept, ignored
        return self

    @field_validator("linkhop_url")
    @classmethod
    def _web_address(cls, v: str) -> str:
        v = v.strip().rstrip("/")
        if v and not v.startswith(("http://", "https://")):
            raise ValueError("linkhop_url must start with http:// or https://")
        return v
