import io

def shrink_image_bytes(img_bytes, size=(24, 24)):
    try:
        from PIL import Image
        img = Image.open(io.BytesIO(img_bytes))
        img = img.convert("RGBA")
        img.thumbnail(size, Image.Resampling.BILINEAR)
        out = io.BytesIO()
        img.save(out, format="PNG", optimize=True)
        return out.getvalue()
    except Exception:
        if len(img_bytes) > 20 * 1024:
            return None
        return img_bytes