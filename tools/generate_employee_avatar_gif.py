#!/usr/bin/env python3
"""
KikoTeam 3D Employee Avatar Packager & Ultra-HD GIF Synthesizer.

Takes 5 pixel-locked 3D images per character:
  - front (master 3D front portrait)
  - left  (3D left 3/4 view)
  - right (3D right 3/4 view)
  - blink_closed (pixel-locked closed eyes edit of front)
  - bright_smile (pixel-locked warm smile edit of front)
  (Optionally accepts half_blink and warm_smile if present, else synthesizes
   zero-shift upper-eyelid descent half-blink and smooth ease smile curves.)

Outputs into <out_dir>/<id>/:
  - front.webp (1024x1024, WebP q92)
  - left.webp  (1024x1024, WebP q92)
  - right.webp (1024x1024, WebP q92)
  - front.gif  (512x512, 20fps / 50ms uniform delay, 64 frames / 3.2s seamless loop)
"""

import argparse
import json
import math
import shutil
import subprocess
import tempfile
from pathlib import Path

import numpy as np
from PIL import Image, ImageFilter


def load_rgb_f32(path: Path) -> np.ndarray:
    return np.asarray(Image.open(path).convert("RGB"), dtype=np.float32)


def blur_mask(mask: np.ndarray, radius: float) -> np.ndarray:
    im = Image.fromarray(np.clip(mask * 255.0, 0, 255).astype(np.uint8), mode="L")
    im = im.filter(ImageFilter.GaussianBlur(radius=radius))
    return np.asarray(im, dtype=np.float32) / 255.0


def dilate_mask(mask: np.ndarray, size: int) -> np.ndarray:
    if size <= 1:
        return mask
    im = Image.fromarray(np.clip(mask * 255.0, 0, 255).astype(np.uint8), mode="L")
    im = im.filter(ImageFilter.MaxFilter(size=size))
    return np.asarray(im, dtype=np.float32) / 255.0


def smoothstep(edge0: float, edge1: float, x: np.ndarray) -> np.ndarray:
    t = np.clip((x - edge0) / (edge1 - edge0 + 1e-6), 0.0, 1.0)
    return t * t * (3.0 - 2.0 * t)


def ease_in_out(t: float) -> float:
    t = max(0.0, min(1.0, t))
    return 0.5 - 0.5 * math.cos(math.pi * t)


def bilinear_sample(img: np.ndarray, map_x: np.ndarray, map_y: np.ndarray) -> np.ndarray:
    h, w, _ = img.shape
    x = np.clip(map_x, 0.0, w - 1.001)
    y = np.clip(map_y, 0.0, h - 1.001)
    x0 = np.floor(x).astype(np.int32)
    y0 = np.floor(y).astype(np.int32)
    x1 = np.minimum(x0 + 1, w - 1)
    y1 = np.minimum(y0 + 1, h - 1)
    wx = (x - x0)[..., None]
    wy = (y - y0)[..., None]
    top = img[y0, x0] * (1.0 - wx) + img[y0, x1] * wx
    bot = img[y1, x0] * (1.0 - wx) + img[y1, x1] * wx
    return top * (1.0 - wy) + bot * wy


def synthesize_half_blink_frame(base: np.ndarray, closed_blink: np.ndarray) -> np.ndarray:
    """Zero-shift upper-eyelid descent curtain: preserves glasses frames & brows 100%."""
    h, w, _ = base.shape
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    nx, ny = xx / w, yy / h
    eye_roi = ((nx >= 0.25) & (nx <= 0.75) & (ny >= 0.34) & (ny <= 0.60)).astype(np.float32)
    diff = np.abs(closed_blink - base).mean(axis=2) * eye_roi
    ys, _ = np.where(diff > 22.0)
    if len(ys) < 20:
        ys, _ = np.where(diff > 12.0)
    if len(ys) < 10:
        return base * 0.5 + closed_blink * 0.5

    y_top, y_bot = float(ys.min()), float(ys.max())
    y_mid = y_top + 0.55 * (y_bot - y_top)
    eye_mask = np.clip(
        blur_mask(dilate_mask((diff > 13.0).astype(np.float32), 15), 8.0) * 1.25, 0.0, 1.0
    ) * blur_mask(eye_roi, 12.0)
    t = np.clip((y_mid - yy) / 14.0 + 0.5, 0.0, 1.0)
    curtain = t * t * (3.0 - 2.0 * t)
    lash_band = np.exp(-((yy - y_mid) / 4.2) ** 2) * eye_mask * (diff > 13.0).astype(np.float32)
    lash_band = blur_mask(lash_band, 2.0)
    w_closed = eye_mask * curtain
    out = base * (1.0 - w_closed[..., None]) + closed_blink * w_closed[..., None]
    out = out * (1.0 - 0.40 * lash_band[..., None])
    return out


def build_expression_masks(
    base: np.ndarray,
    closed_blink: np.ndarray,
    bright_smile: np.ndarray,
) -> tuple[np.ndarray, np.ndarray]:
    h, w, _ = base.shape
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    nx, ny = xx / w, yy / h

    eye_roi = ((nx >= 0.25) & (nx <= 0.75) & (ny >= 0.33) & (ny <= 0.60)).astype(np.float32)
    eye_diff = np.abs(closed_blink - base).mean(axis=2) * eye_roi
    eye_bin = (eye_diff > 10.5).astype(np.float32)
    eye_mask = blur_mask(dilate_mask(eye_bin, 21), radius=13.0)
    eye_mask = np.clip(eye_mask * 1.35, 0.0, 1.0) * blur_mask(eye_roi, 16.0)

    smile_roi = ((nx >= 0.27) & (nx <= 0.73) & (ny >= 0.44) & (ny <= 0.78)).astype(np.float32)
    smile_diff = np.abs(bright_smile - base).mean(axis=2) * smile_roi
    smile_bin = (smile_diff > 8.0).astype(np.float32)
    smile_mask = blur_mask(dilate_mask(smile_bin, 27), radius=19.0)
    smile_mask = np.clip(smile_mask * 1.45, 0.0, 1.0) * blur_mask(smile_roi, 20.0)

    return eye_mask[..., None], smile_mask[..., None]


def build_hair_sway_fields(base: np.ndarray, hair_style: str) -> dict[str, np.ndarray]:
    h, w, _ = base.shape
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    nx, ny = xx / w, yy / h

    bg_samples = np.concatenate([
        base[:48, :48].reshape(-1, 3),
        base[:48, -48:].reshape(-1, 3),
    ], axis=0)
    bg_rgb = np.median(bg_samples, axis=0)
    bg_dist = np.linalg.norm(base - bg_rgb[None, None, :], axis=2)

    # Support dark, chestnut, auburn, blonde, AND silver/gray hair by detecting non-background hair zones
    lum = 0.299 * base[:, :, 0] + 0.587 * base[:, :, 1] + 0.114 * base[:, :, 2]
    # Non-skin/non-bg hair core: either dark/medium hair OR gray/silver distinct from pastel peach/mint bg
    sat = (base.max(axis=2) - base.min(axis=2)) / (base.max(axis=2) + 1e-4)
    hair_core = (((lum < 145.0) & (bg_dist > 45.0)) | ((bg_dist > 42.0) & (sat < 0.14) & (ny < 0.42))).astype(np.float32)

    if hair_style in ("long_lob", "long_wavy", "ponytail"):
        face_ell = ((nx - 0.50) / 0.23) ** 2 + ((ny - 0.52) / 0.22) ** 2
        face_protect = smoothstep(1.18, 0.85, face_ell)
        ear_l = smoothstep(0.075, 0.04, np.hypot(nx - 0.28, ny - 0.525))
        ear_r = smoothstep(0.075, 0.04, np.hypot(nx - 0.72, ny - 0.525))
        neck_p = smoothstep(0.70, 0.77, ny) * smoothstep(0.16, 0.26, nx) * smoothstep(0.84, 0.74, nx)
        shoulder_p = smoothstep(0.86, 0.92, ny)
        rigid = np.clip(np.maximum.reduce([face_protect, ear_l, ear_r, neck_p, shoulder_p]), 0.0, 1.0)
        rigid = blur_mask(rigid, radius=14.0)

        lob_hair = hair_core * smoothstep(0.38, 0.54, ny) * smoothstep(0.92, 0.83, ny) * (1.0 - rigid)
        lob_field = blur_mask(dilate_mask(lob_hair, 55), radius=24.0)
        pendulum = smoothstep(0.40, 0.78, ny) * smoothstep(0.94, 0.86, ny)
        sway_main = lob_field * pendulum * (1.0 - rigid)

        bangs_roi = (
            smoothstep(0.24, 0.32, nx) * smoothstep(0.76, 0.68, nx)
            * smoothstep(0.18, 0.26, ny) * smoothstep(0.41, 0.34, ny)
        )
        bangs_hair = blur_mask(hair_core * bangs_roi, radius=6.0)
        sway_bangs = bangs_hair * (1.0 - smoothstep(0.38, 0.42, ny))

        return {
            "sway_main": sway_main,
            "sway_bangs": sway_bangs,
            "phase_y": ny,
            "phase_x": nx,
            "amp_main_x": 12.0 if hair_style != "long_wavy" else 13.5,
            "amp_main_y": 3.2,
            "amp_bangs_x": 4.0,
            "amp_bangs_y": 1.3,
        }
    elif hair_style == "updo_bangs":
        face_ell = ((nx - 0.50) / 0.23) ** 2 + ((ny - 0.52) / 0.22) ** 2
        face_protect = smoothstep(1.18, 0.85, face_ell)
        ear_l = smoothstep(0.08, 0.04, np.hypot(nx - 0.27, ny - 0.525))
        ear_r = smoothstep(0.08, 0.04, np.hypot(nx - 0.73, ny - 0.525))
        lower_p = smoothstep(0.66, 0.74, ny)
        rigid = np.clip(np.maximum.reduce([face_protect, ear_l, ear_r, lower_p]), 0.0, 1.0)
        rigid = blur_mask(rigid, radius=14.0)

        # Wispy side strands near cheeks/ears + upper crown wisps
        side_wisps = hair_core * smoothstep(0.36, 0.50, ny) * smoothstep(0.72, 0.62, ny) * (1.0 - rigid)
        top_hair = hair_core * smoothstep(0.34, 0.16, ny) * (1.0 - rigid)
        sway_main = blur_mask(dilate_mask(np.maximum(side_wisps, top_hair), 43), radius=20.0) * (1.0 - rigid)

        bangs_roi = (
            smoothstep(0.26, 0.33, nx) * smoothstep(0.74, 0.67, nx)
            * smoothstep(0.18, 0.25, ny) * smoothstep(0.40, 0.34, ny)
        )
        sway_bangs = blur_mask(hair_core * bangs_roi, radius=6.0) * (1.0 - smoothstep(0.37, 0.41, ny))

        return {
            "sway_main": sway_main,
            "sway_bangs": sway_bangs,
            "phase_y": ny,
            "phase_x": nx,
            "amp_main_x": 8.0,
            "amp_main_y": 2.4,
            "amp_bangs_x": 4.4,
            "amp_bangs_y": 1.5,
        }
    else:
        # short_fluffy / short_neat
        face_ell = ((nx - 0.50) / 0.235) ** 2 + ((ny - 0.53) / 0.235) ** 2
        face_protect = smoothstep(1.18, 0.86, face_ell)
        glasses_p = (
            smoothstep(0.22, 0.28, nx) * smoothstep(0.78, 0.72, nx)
            * smoothstep(0.36, 0.41, ny) * smoothstep(0.60, 0.54, ny)
        )
        ear_l = smoothstep(0.08, 0.04, np.hypot(nx - 0.245, ny - 0.525))
        ear_r = smoothstep(0.08, 0.04, np.hypot(nx - 0.755, ny - 0.525))
        lower_p = smoothstep(0.66, 0.74, ny)
        rigid = np.clip(np.maximum.reduce([face_protect, glasses_p, ear_l, ear_r, lower_p]), 0.0, 1.0)
        rigid = blur_mask(rigid, radius=14.0)

        top_hair = hair_core * smoothstep(0.42, 0.25, ny) * (1.0 - rigid)
        top_field = blur_mask(dilate_mask(top_hair, 51), radius=22.0)
        crown_ramp = smoothstep(0.38, 0.08, ny)
        sway_main = top_field * crown_ramp * (1.0 - rigid)

        bangs_roi = (
            smoothstep(0.28, 0.35, nx) * smoothstep(0.72, 0.65, nx)
            * smoothstep(0.18, 0.24, ny) * smoothstep(0.37, 0.32, ny)
        )
        bangs_hair = blur_mask(hair_core * bangs_roi, radius=5.0)
        sway_bangs = bangs_hair * (1.0 - smoothstep(0.35, 0.38, ny))

        return {
            "sway_main": sway_main,
            "sway_bangs": sway_bangs,
            "phase_y": ny,
            "phase_x": nx,
            "amp_main_x": 8.8 if hair_style == "short_fluffy" else 6.5,
            "amp_main_y": 2.8 if hair_style == "short_fluffy" else 2.0,
            "amp_bangs_x": 4.5 if hair_style == "short_fluffy" else 3.2,
            "amp_bangs_y": 1.5,
        }


def compose_expression(
    base: np.ndarray,
    half_blink: np.ndarray,
    closed_blink: np.ndarray,
    warm_smile: np.ndarray | None,
    bright_smile: np.ndarray,
    eye_mask: np.ndarray,
    smile_mask: np.ndarray,
    blink_state: float,
    smile_amount: float,
) -> np.ndarray:
    frame = base.copy()

    if smile_amount > 1e-4:
        if warm_smile is not None:
            if smile_amount <= 0.5:
                a = smile_amount * 2.0
                smile_src = base * (1.0 - a) + warm_smile * a
            else:
                a = (smile_amount - 0.5) * 2.0
                smile_src = warm_smile * (1.0 - a) + bright_smile * a
        else:
            smile_src = base * (1.0 - smile_amount) + bright_smile * smile_amount
        frame = frame * (1.0 - smile_mask) + smile_src * smile_mask

    if blink_state > 1e-4:
        if blink_state <= 0.5:
            a = blink_state * 2.0
            eye_src = frame * (1.0 - a) + half_blink * a
        else:
            a = (blink_state - 0.5) * 2.0
            eye_src = half_blink * (1.0 - a) + closed_blink * a
        frame = frame * (1.0 - eye_mask) + eye_src * eye_mask

    return frame


def package_character(
    char_id: str,
    front_path: Path,
    left_path: Path,
    right_path: Path,
    closed_blink_path: Path,
    bright_smile_path: Path,
    hair_style: str,
    out_dir: Path,
    half_blink_path: Path | None = None,
    warm_smile_path: Path | None = None,
    fps: int = 20,
    num_frames: int = 64,
    gif_size: int = 512,
) -> dict:
    out_dir.mkdir(parents=True, exist_ok=True)

    # 1. Export crisp 1024x1024 ultra-HD WebP for front, left, right
    for angle, src in (("front", front_path), ("left", left_path), ("right", right_path)):
        im = Image.open(src).convert("RGB")
        if im.size != (1024, 1024):
            im = im.resize((1024, 1024), Image.Resampling.LANCZOS)
        im.save(out_dir / f"{angle}.webp", "WEBP", quality=92, method=6)

    # 2. Load 1024x1024 keyframes
    base = load_rgb_f32(front_path)
    closed_blink = load_rgb_f32(closed_blink_path)
    bright_smile = load_rgb_f32(bright_smile_path)
    if base.shape[:2] != (1024, 1024):
        base = np.asarray(Image.fromarray(base.astype(np.uint8)).resize((1024, 1024), Image.Resampling.LANCZOS), dtype=np.float32)
    if closed_blink.shape[:2] != (1024, 1024):
        closed_blink = np.asarray(Image.fromarray(closed_blink.astype(np.uint8)).resize((1024, 1024), Image.Resampling.LANCZOS), dtype=np.float32)
    if bright_smile.shape[:2] != (1024, 1024):
        bright_smile = np.asarray(Image.fromarray(bright_smile.astype(np.uint8)).resize((1024, 1024), Image.Resampling.LANCZOS), dtype=np.float32)

    if half_blink_path and half_blink_path.exists():
        half_blink = load_rgb_f32(half_blink_path)
    else:
        half_blink = synthesize_half_blink_frame(base, closed_blink)

    warm_smile = load_rgb_f32(warm_smile_path) if (warm_smile_path and warm_smile_path.exists()) else None

    h, w, _ = base.shape
    eye_mask, smile_mask = build_expression_masks(base, closed_blink, bright_smile)
    hair = build_hair_sway_fields(base, hair_style)
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    hair_active = (hair["sway_main"] > 0.008) | (hair["sway_bangs"] > 0.008)

    tmp_dir = Path(tempfile.mkdtemp(prefix=f"kiko_v3_{char_id}_"))
    out_gif = out_dir / "front.gif"
    try:
        for i in range(num_frames):
            u = i / num_frames
            omega = 2.0 * math.pi * u

            if i == 9:
                blink_s = 0.5
            elif i in (10, 11):
                blink_s = 1.0
            elif i == 12:
                blink_s = 0.5
            else:
                blink_s = 0.0

            if 20 <= i < 28:
                smile_s = ease_in_out((i - 20) / 8.0)
            elif 28 <= i <= 42:
                smile_s = 1.0
            elif 42 < i <= 52:
                smile_s = 1.0 - ease_in_out((i - 42) / 10.0)
            else:
                smile_s = 0.0

            expr = compose_expression(
                base, half_blink, closed_blink, warm_smile, bright_smile,
                eye_mask, smile_mask, blink_s, smile_s,
            )

            wave_main = (
                0.68 * np.sin(omega - 4.2 * hair["phase_y"])
                + 0.32 * np.sin(2.0 * omega - 6.5 * hair["phase_y"] + 0.55)
            )
            wave_bangs = (
                0.70 * np.sin(omega - 3.0 * hair["phase_x"] + 0.4)
                + 0.30 * np.sin(2.0 * omega + 1.1)
            )
            dx_hair = (
                hair["sway_main"] * hair["amp_main_x"] * wave_main
                + hair["sway_bangs"] * hair["amp_bangs_x"] * wave_bangs
            )
            dy_hair = (
                hair["sway_main"] * hair["amp_main_y"] * np.cos(omega - 4.2 * hair["phase_y"])
                + hair["sway_bangs"] * hair["amp_bangs_y"] * np.cos(omega + 0.4)
            )

            warped = expr.copy()
            warped_hair = bilinear_sample(expr, xx - dx_hair, yy - dy_hair)
            warped[hair_active] = warped_hair[hair_active]

            im_out = Image.fromarray(np.clip(warped, 0, 255).astype(np.uint8), mode="RGB").resize(
                (gif_size, gif_size), Image.Resampling.LANCZOS
            )
            im_out.save(tmp_dir / f"frame_{i:04d}.png", "PNG")

        palette_path = tmp_dir / "palette.png"
        subprocess.run([
            "ffmpeg", "-y", "-v", "error",
            "-framerate", str(fps),
            "-i", str(tmp_dir / "frame_%04d.png"),
            "-vf", "palettegen=max_colors=256:reserve_transparent=1:stats_mode=diff",
            str(palette_path),
        ], check=True)
        subprocess.run([
            "ffmpeg", "-y", "-v", "error",
            "-framerate", str(fps),
            "-i", str(tmp_dir / "frame_%04d.png"),
            "-i", str(palette_path),
            "-lavfi", "paletteuse=dither=bayer:bayer_scale=5:diff_mode=rectangle",
            "-loop", "0",
            str(out_gif),
        ], check=True)

        return {
            "id": char_id,
            "gif_kb": round(out_gif.stat().st_size / 1024.0, 1),
            "front_webp_kb": round((out_dir / "front.webp").stat().st_size / 1024.0, 1),
            "left_webp_kb": round((out_dir / "left.webp").stat().st_size / 1024.0, 1),
            "right_webp_kb": round((out_dir / "right.webp").stat().st_size / 1024.0, 1),
        }
    finally:
        shutil.rmtree(tmp_dir, ignore_errors=True)


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--id", required=True)
    p.add_argument("--front", required=True)
    p.add_argument("--left", required=True)
    p.add_argument("--right", required=True)
    p.add_argument("--blink", required=True)
    p.add_argument("--smile", required=True)
    p.add_argument("--half-blink", default="")
    p.add_argument("--warm-smile", default="")
    p.add_argument("--hair-style", default="short_fluffy")
    p.add_argument("--out-dir", required=True)
    p.add_argument("--gif-size", type=int, default=512)
    args = p.parse_args()

    res = package_character(
        char_id=args.id,
        front_path=Path(args.front),
        left_path=Path(args.left),
        right_path=Path(args.right),
        closed_blink_path=Path(args.blink),
        bright_smile_path=Path(args.smile),
        hair_style=args.hair_style,
        out_dir=Path(args.out_dir),
        half_blink_path=Path(args.half_blink) if args.half_blink else None,
        warm_smile_path=Path(args.warm_smile) if args.warm_smile else None,
        gif_size=args.gif_size,
    )
    print(json.dumps(res))


if __name__ == "__main__":
    main()
