"""tidal profiles

Sign-in moves from Last.fm to Tidal. users.lastfm_username becomes the
public username, profiles get the Tidal user id they sign in with, and the
Last.fm session key, the disconnected flag and the poller's sync_state go.
The allowlist holds email addresses now; its Last.fm names cannot be
converted and are deleted.

Revision ID: b9c3e5f17a42
Revises: e7d3a1c95b20
Create Date: 2026-12-12 18:00:00.000000

"""
from typing import Sequence, Union

from alembic import op
import sqlalchemy as sa


revision: str = "b9c3e5f17a42"
down_revision: Union[str, Sequence[str], None] = "e7d3a1c95b20"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None


def upgrade() -> None:
    op.alter_column("users", "lastfm_username", new_column_name="username")
    op.execute("ALTER TABLE users RENAME CONSTRAINT users_lastfm_username_key TO users_username_key")
    op.create_index(
        "uq_users_username_lower", "users", [sa.literal_column("lower(username)")], unique=True
    )
    op.add_column("users", sa.Column("tidal_user_id", sa.String(length=64), nullable=True))
    op.create_unique_constraint("users_tidal_user_id_key", "users", ["tidal_user_id"])
    op.drop_column("users", "lastfm_session_key")
    op.drop_column("users", "disconnected")

    op.execute("DELETE FROM allowlist_entries")
    op.drop_index("uq_allowlist_entry_username", table_name="allowlist_entries")
    op.alter_column("allowlist_entries", "lastfm_username", new_column_name="email")
    op.create_index(
        "uq_allowlist_entry_email", "allowlist_entries",
        [sa.literal_column("lower(email)")], unique=True,
    )

    op.drop_table("sync_state")


def downgrade() -> None:
    op.create_table(
        "sync_state",
        sa.Column("user_id", sa.Integer(), nullable=False),
        sa.Column("last_played_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("last_synced_at", sa.DateTime(timezone=True), nullable=True),
        sa.ForeignKeyConstraint(["user_id"], ["users.id"], ondelete="CASCADE"),
        sa.PrimaryKeyConstraint("user_id"),
    )

    op.execute("DELETE FROM allowlist_entries")
    op.drop_index("uq_allowlist_entry_email", table_name="allowlist_entries")
    op.alter_column("allowlist_entries", "email", new_column_name="lastfm_username")
    op.create_index(
        "uq_allowlist_entry_username", "allowlist_entries",
        [sa.literal_column("lower(lastfm_username)")], unique=True,
    )

    op.add_column(
        "users",
        sa.Column("disconnected", sa.Boolean(), server_default=sa.text("false"), nullable=False),
    )
    op.add_column(
        "users",
        sa.Column("lastfm_session_key", sa.Text(), server_default="", nullable=False),
    )
    op.alter_column("users", "lastfm_session_key", server_default=None)
    op.drop_constraint("users_tidal_user_id_key", "users", type_="unique")
    op.drop_column("users", "tidal_user_id")
    op.drop_index("uq_users_username_lower", table_name="users")
    op.execute("ALTER TABLE users RENAME CONSTRAINT users_username_key TO users_lastfm_username_key")
    op.alter_column("users", "username", new_column_name="lastfm_username")
