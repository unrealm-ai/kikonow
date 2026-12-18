#!/usr/bin/env python3
"""Sync web/public/employee-avatars/v3/manifest.json and preset counts from completed avatar folders."""
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
V3_DIR = ROOT / "web/public/employee-avatars/v3"


def collect_complete_entries() -> list[dict]:
    entries = []
    for d in sorted(V3_DIR.iterdir()):
        if not d.is_dir() or not d.name.isdigit():
            continue
        required = ["profile.json", "profile.md", "front.webp", "left.webp", "right.webp", "front.gif"]
        if not all((d / f).exists() and (d / f).stat().st_size > 0 for f in required):
            continue
        prof = json.loads((d / "profile.json").read_text(encoding="utf-8"))
        entries.append({
            "id": d.name,
            "preset_id": prof.get("preset_id", f"v3-{d.name}"),
            "codename": prof["codename"],
            "tone": prof["tone"],
            "background_hex": prof["background_hex"],
            "gender": prof["demographics"]["gender"],
            "age_range": prof["demographics"]["age_range"],
            "vibe": prof["vibe"],
            "profile": f"{d.name}/profile.json",
            "profile_md": f"{d.name}/profile.md",
            "assets": {
                "front": f"{d.name}/front.webp",
                "left": f"{d.name}/left.webp",
                "right": f"{d.name}/right.webp",
                "animated_gif": f"{d.name}/front.gif",
            },
        })
    return entries


def main() -> None:
    entries = collect_complete_entries()
    manifest = {
        "schema_version": 1,
        "series": "v3",
        "count": len(entries),
        "target_count": len(entries),
        "specs": {
            "static_angles": ["left", "front", "right"],
            "static_format": "webp (1024x1024, q92)",
            "animated_format": "gif (512x512, 20fps / 50ms uniform delay, 64 frames / 3.20s seamless loop)",
            "motion_actions": ["blink", "warm_smile", "gentle_hair_sway"],
        },
        "employees": entries,
    }
    (V3_DIR / "manifest.json").write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
    )
    print(f"Synced manifest.json with {len(entries)} complete v3 avatars.")


if __name__ == "__main__":
    main()
