"""Load and pack shader images without retaining their staging paths."""

import bpy


def load_packed_texture(path, colour, digest):
    image = bpy.data.images.load(str(path), check_existing=False)
    try:
        image.colorspace_settings.name = colour
        image.alpha_mode = "CHANNEL_PACKED"

        # Blender serializes all 1024 bytes of the path field. A shorter
        # assignment leaves bytes from the old path after the terminator.
        image.filepath_raw = "/" * 1023
        image.filepath_raw = "//" + path.name

        # Supply the original encoded bytes so the packed file is created
        # with the safe path and the texture retains its full precision.
        data = path.read_bytes()
        image.pack(data=data, data_len=len(data))
        image["norftech_sha256"] = digest
    except Exception:
        bpy.data.images.remove(image)
        raise
    return image
