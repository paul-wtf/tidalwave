"""album and track merges

Revision ID: d4e81a3c9f02
Revises: 9f4c2b8a7d11
Create Date: 2026-12-01 23:59:00.000000

"""
from collections.abc import Sequence

import sqlalchemy as sa
from alembic import op

revision: str = "d4e81a3c9f02"
down_revision: str | Sequence[str] | None = "9f4c2b8a7d11"
branch_labels: str | Sequence[str] | None = None
depends_on: str | Sequence[str] | None = None


def upgrade() -> None:
    """Upgrade schema."""
    op.add_column("listens", sa.Column("track_title_raw", sa.Text(), nullable=True))
    op.add_column("listens", sa.Column("album_raw", sa.Text(), nullable=True))
    op.execute("UPDATE listens SET track_title_raw = track_title, album_raw = album")
    op.alter_column("listens", "track_title_raw", nullable=False)

    op.drop_constraint("uq_listen_dedup", "listens", type_="unique")
    op.create_unique_constraint(
        "uq_listen_dedup",
        "listens",
        ["user_id", "artist_raw", "track_title_raw", "played_at"],
    )

    op.create_table(
        "album_merges",
        sa.Column("id", sa.Integer(), autoincrement=True, nullable=False),
        sa.Column("user_id", sa.Integer(), nullable=False),
        sa.Column("artist", sa.Text(), nullable=False),
        sa.Column("variant", sa.Text(), nullable=False),
        sa.Column("canonical", sa.Text(), nullable=False),
        sa.Column(
            "created_at",
            sa.DateTime(timezone=True),
            server_default=sa.text("now()"),
            nullable=False,
        ),
        sa.ForeignKeyConstraint(["user_id"], ["users.id"], ondelete="CASCADE"),
        sa.PrimaryKeyConstraint("id"),
        sa.UniqueConstraint("user_id", "artist", "variant", name="uq_album_merge_variant"),
    )
    op.create_table(
        "track_merges",
        sa.Column("id", sa.Integer(), autoincrement=True, nullable=False),
        sa.Column("user_id", sa.Integer(), nullable=False),
        sa.Column("artist", sa.Text(), nullable=False),
        sa.Column("variant", sa.Text(), nullable=False),
        sa.Column("canonical", sa.Text(), nullable=False),
        sa.Column(
            "created_at",
            sa.DateTime(timezone=True),
            server_default=sa.text("now()"),
            nullable=False,
        ),
        sa.ForeignKeyConstraint(["user_id"], ["users.id"], ondelete="CASCADE"),
        sa.PrimaryKeyConstraint("id"),
        sa.UniqueConstraint("user_id", "artist", "variant", name="uq_track_merge_variant"),
    )


def downgrade() -> None:
    """Downgrade schema."""
    op.drop_table("track_merges")
    op.drop_table("album_merges")
    op.drop_constraint("uq_listen_dedup", "listens", type_="unique")
    op.create_unique_constraint(
        "uq_listen_dedup",
        "listens",
        ["user_id", "artist_raw", "track_title", "played_at"],
    )
    op.drop_column("listens", "album_raw")
    op.drop_column("listens", "track_title_raw")
