"""direct scrobbling

Adds scrobble tokens, the now-playing row a scrobbler reports, the token a
listen came through, and the sources each lookup cache row was asked of.

Revision ID: e7d3a1c95b20
Revises: d4e81a3c9f02
Create Date: 2026-12-09 15:00:00.000000

"""
from collections.abc import Sequence

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects import postgresql

revision: str = "e7d3a1c95b20"
down_revision: str | Sequence[str] | None = "d4e81a3c9f02"
branch_labels: str | Sequence[str] | None = None
depends_on: str | Sequence[str] | None = None

_LOOKUP_TABLES = ("track_durations", "album_art", "artist_tags")


def upgrade() -> None:
    """Upgrade schema."""
    op.create_table(
        "scrobble_tokens",
        sa.Column("id", sa.Integer(), autoincrement=True, nullable=False),
        sa.Column("user_id", sa.Integer(), nullable=False),
        sa.Column("label", sa.Text(), nullable=True),
        sa.Column("token_hash", sa.String(length=64), nullable=False),
        sa.Column(
            "created_at",
            sa.DateTime(timezone=True),
            server_default=sa.text("now()"),
            nullable=False,
        ),
        sa.Column("last_used_at", sa.DateTime(timezone=True), nullable=True),
        sa.ForeignKeyConstraint(["user_id"], ["users.id"], ondelete="CASCADE"),
        sa.PrimaryKeyConstraint("id"),
        sa.UniqueConstraint("token_hash", name="uq_scrobble_token_hash"),
    )
    op.create_index("ix_scrobble_tokens_user_id", "scrobble_tokens", ["user_id"])

    op.create_table(
        "now_playing",
        sa.Column("user_id", sa.Integer(), nullable=False),
        sa.Column("artist", sa.Text(), nullable=False),
        sa.Column("track", sa.Text(), nullable=False),
        sa.Column("album", sa.Text(), nullable=True),
        sa.Column("started_at", sa.DateTime(timezone=True), nullable=False),
        sa.Column("expires_at", sa.DateTime(timezone=True), nullable=False),
        sa.ForeignKeyConstraint(["user_id"], ["users.id"], ondelete="CASCADE"),
        sa.PrimaryKeyConstraint("user_id"),
    )

    op.add_column("listens", sa.Column("scrobble_token_id", sa.Integer(), nullable=True))
    op.create_foreign_key(
        "listens_scrobble_token_id_fkey",
        "listens",
        "scrobble_tokens",
        ["scrobble_token_id"],
        ["id"],
        ondelete="SET NULL",
    )
    op.create_index("ix_listens_scrobble_token_id", "listens", ["scrobble_token_id"])

    for table in _LOOKUP_TABLES:
        op.add_column(
            table,
            sa.Column(
                "sources_asked",
                postgresql.ARRAY(sa.Text()),
                server_default=sa.text("'{}'"),
                nullable=False,
            ),
        )
        op.execute(f"UPDATE {table} SET sources_asked = '{{lastfm}}'")


def downgrade() -> None:
    """Downgrade schema."""
    for table in reversed(_LOOKUP_TABLES):
        op.drop_column(table, "sources_asked")
    op.drop_index("ix_listens_scrobble_token_id", table_name="listens")
    op.drop_constraint("listens_scrobble_token_id_fkey", "listens", type_="foreignkey")
    op.drop_column("listens", "scrobble_token_id")
    op.drop_table("now_playing")
    op.drop_index("ix_scrobble_tokens_user_id", table_name="scrobble_tokens")
    op.drop_table("scrobble_tokens")
