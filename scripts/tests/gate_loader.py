"""Загрузка пакета code_gates в тестах без правки sys.path."""

from __future__ import annotations

import importlib
import importlib.util
import sys
from pathlib import Path

SCRIPTS_DIR = Path(__file__).resolve().parents[1]
PKG_DIR = SCRIPTS_DIR / "code_gates"
GATE = SCRIPTS_DIR / "code-gates"
# WHY: mutmut называет мутантов по пути файла от корня прогона (scripts.code_gates.core),
# и трамплин включает мутанта только при совпадении имени модуля — регистрируем пакет так же.
PACKAGE = ".".join(PKG_DIR.relative_to(SCRIPTS_DIR.parent).parts)

# WHY: импорт пакета пишет scripts/code_gates/__pycache__ рядом с кодом — мусор в git status.
sys.dont_write_bytecode = True


def load_package():
    if PACKAGE in sys.modules:
        return sys.modules[PACKAGE]
    spec = importlib.util.spec_from_file_location(
        PACKAGE, PKG_DIR / "__init__.py", submodule_search_locations=[str(PKG_DIR)]
    )
    module = importlib.util.module_from_spec(spec)
    sys.modules[PACKAGE] = module
    spec.loader.exec_module(module)
    return module


def load(name: str):
    load_package()
    return importlib.import_module(f"{PACKAGE}.{name}")
