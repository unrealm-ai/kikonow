<!-- Modified for KIKO; see the root NOTICE. -->

# KIKONOW 3D Virtual AI Employee Avatar Library (v3)

This directory stores KIKONOW's dedicated 3D virtual AI employee avatar assets in numbered character subdirectories (`001/`–`072/`, 72 animated portraits in total).

- 简体中文：[README.md](README.md) · English: `README_EN.md`

## Per-Character Directory Layout

Each numbered subdirectory (e.g. `001/`) ships only the animated portrait asset rendered by the frontend at runtime:

| File | Specification |
| --- | --- |
| `front.gif` | Ultra-HD seamless looping animated GIF (`512 × 512`, 20fps / uniform 50ms frame delay, blinking, warm smile, gentle hair sway; encoded with `ffmpeg` 2-pass palette for direct frontend `<img>` use) |

## Preset IDs & Color Cadence

- Preset identifiers follow `v3-001`, `v3-002`, ..., fully decoupled from and backwards-compatible with legacy `cn-v2-01`..`cn-v2-27`.
- Odd IDs use KIKO's warm pastel peach backdrop (`#FCE6D4`); even IDs use KIKO's cool pastel mint backdrop (`#D8F5E5`) for balanced alternation across the hero orbit and directory cards.

## Provenance & Licensing

These presets are produced with image-generation tools and our local `ffmpeg` synthesizer (`tools/generate_employee_avatar_gif.py`), with zero runtime hotlinks or external uploads. Rights licensable by the project are provided under the repository root `LICENSE`; copyrightability of AI-generated assets is not warranted in all jurisdictions. Numbers identify visual presets only and do not represent real individuals.
