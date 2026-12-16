"""Load addon/grid as a package without importing the add-on (which needs Blender)."""

import importlib.util
from pathlib import Path
import sys

ROOT = Path(__file__).resolve().parents[1]


def load():
    if "norftech_grid" in sys.modules:
        return sys.modules["norftech_grid"]
    spec = importlib.util.spec_from_file_location(
        "norftech_grid", ROOT / "addon" / "grid" / "__init__.py",
        submodule_search_locations=[str(ROOT / "addon" / "grid")])
    module = importlib.util.module_from_spec(spec)
    sys.modules["norftech_grid"] = module
    spec.loader.exec_module(module)
    return module


def sub(name):
    load()
    return importlib.import_module(f"norftech_grid.{name}")


FIXTURE = ROOT / "tests" / "fixtures" / "catalogue-sample.csv"
