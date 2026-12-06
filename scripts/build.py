#!/usr/bin/env python3
import argparse
import os
import re
import subprocess
from pathlib import Path


def read_default_version(root: Path) -> str:
    for name in ("version.go", "main.go"):
        p = root / name
        if p.exists():
            m = re.search(r'var\s+version\s*=\s*"([^"]+)"', p.read_text(encoding="utf-8"))
            if m:
                return m.group(1)
    return "0.0.0"


def main() -> None:
    root = Path(__file__).resolve().parent.parent
    parser = argparse.ArgumentParser(description="Build go-http-file-server for Linux and Windows amd64")
    parser.add_argument("--version", default=os.environ.get("GITHUB_REF_NAME", "").lstrip("v") or read_default_version(root))
    parser.add_argument("--out", default="build", help="output directory")
    args = parser.parse_args()

    ver = args.version.lstrip("v")
    tag = f"v{ver}"
    out_dir = root / args.out
    out_dir.mkdir(parents=True, exist_ok=True)

    targets = [
        ("linux", "amd64", f"go-http-file-server-{tag}-linux-amd64"),
        ("windows", "amd64", f"go-http-file-server-{tag}-windows-amd64.exe"),
    ]

    for goos, goarch, filename in targets:
        out_path = out_dir / filename
        env = os.environ.copy()
        env["CGO_ENABLED"] = "0"
        env["GOOS"] = goos
        env["GOARCH"] = goarch
        cmd = [
            "go",
            "build",
            "-trimpath",
            f"-ldflags=-s -w -X main.version={ver}",
            "-o",
            str(out_path),
            ".",
        ]
        print(f"Building {out_path} ({goos}/{goarch}) ...")
        subprocess.run(cmd, cwd=root, env=env, check=True)

    print("Done.")


if __name__ == "__main__":
    main()
