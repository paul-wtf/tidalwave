from __future__ import annotations

from sqlalchemy import ColumnElement, any_, case, func, literal
from sqlalchemy.orm import InstrumentedAttribute


def was_asked(column: InstrumentedAttribute[list[str]], source: str) -> ColumnElement[bool]:
    return literal(source) == any_(column)


def with_source(column: InstrumentedAttribute[list[str]], source: str) -> ColumnElement[list[str]]:
    """``column`` with ``source`` appended unless it is already there."""
    return case((was_asked(column, source), column), else_=func.array_append(column, source))
