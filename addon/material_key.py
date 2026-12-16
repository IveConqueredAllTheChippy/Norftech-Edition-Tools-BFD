"""The key under which an imported material is reused (`norftech_recipe`, `norftech_building`).

A material's key hashes its inputs (settings and texture hashes). It cannot see the code that builds the
material, so two add-ons (or two versions) that build it differently would reuse each other's materials
wrongly. MATERIAL_FORMAT stands for that code: raise it in any commit that changes how a material is
built, that is `armour.py`, `building.py`, `shaders.py` or the shader library in `shaders/`. A material
keeps its key only while the code that made it is the same as the code that would make it now.
"""

import hashlib
import json

MATERIAL_FORMAT = 1


def key(payload):
    """The reuse key for a material built from `payload`, a JSON-able list of its inputs."""
    return hashlib.sha256(json.dumps([MATERIAL_FORMAT, payload], sort_keys=True).encode()).hexdigest()
