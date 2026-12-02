"""share now playing, album metadata, and loved listens

Revision ID: 9f4c2b8a7d11
Revises: c8cc26e5b57f
Create Date: 2026-12-01 21:30:00.000000

"""
from collections.abc import Sequence

import sqlalchemy as sa
from alembic import op

revision: str = "9f4c2b8a7d11"
down_revision: str | Sequence[str] | None = "c8cc26e5b57f"
branch_labels: str | Sequence[str] | None = None
depends_on: str | Sequence[str] | None = None


def upgrade() -> None:
    """Upgrade schema."""
    op.add_column(
        "shares",
        sa.Column(
            "include_now_playing",
            sa.Boolean(),
            nullable=False,
            server_default=sa.text("false"),
        ),
    )
    op.add_column("album_art", sa.Column("mbid", sa.String(length=36), nullable=True))
    op.add_column("album_art", sa.Column("track_count", sa.Integer(), nullable=True))
    op.add_column(
        "listens",
        sa.Column(
            "loved",
            sa.Boolean(),
            nullable=False,
            server_default=sa.text("false"),
        ),
    )


def downgrade() -> None:
    """Downgrade schema."""
    op.drop_column("listens", "loved")
    op.drop_column("album_art", "track_count")
    op.drop_column("album_art", "mbid")
    op.drop_column("shares", "include_now_playing")
