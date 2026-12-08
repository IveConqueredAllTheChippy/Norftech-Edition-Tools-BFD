"""Blender assertions launched by test_textures.py."""

from hashlib import sha256
from importlib.util import module_from_spec, spec_from_file_location
from pathlib import Path
from tempfile import TemporaryDirectory

import bpy


spec = spec_from_file_location("textures", Path(__file__).resolve().parents[1] / "addon/textures.py")
textures = module_from_spec(spec)
spec.loader.exec_module(textures)

with TemporaryDirectory(prefix="norftech-textures-") as directory:
    folder = Path(directory)
    marker = "synthetic-staging-path"
    source = folder / marker / "test.png"
    source.parent.mkdir()
    fixture = bpy.data.images.new("Test fixture", 2, 2)
    fixture.pixels[:] = [1.0, 0.25, 0.5, 1.0] * 4
    fixture.filepath_raw = str(source)
    fixture.file_format = "PNG"
    fixture.save()
    bpy.data.images.remove(fixture)

    encoded = source.read_bytes()
    digest = sha256(encoded).hexdigest()
    image = textures.load_packed_texture(source, "Non-Color", digest)
    name = image.name
    image.use_fake_user = True
    source.unlink()

    saved = folder / "packed.blend"
    bpy.ops.wm.save_as_mainfile(filepath=str(saved), compress=False)
    assert marker.encode() not in saved.read_bytes()
    bpy.ops.wm.open_mainfile(filepath=str(saved), use_scripts=False)
    image = bpy.data.images[name]
    assert image.filepath == "//test.png"
    assert image.colorspace_settings.name == "Non-Color"
    assert image.alpha_mode == "CHANNEL_PACKED"
    assert image["norftech_sha256"] == digest
    assert image.packed_file.data == encoded
    assert tuple(image.size) == (2, 2)
    assert image.pixels[0] == 1.0
