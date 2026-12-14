import hashlib
import io
import os
import random
import shutil
import subprocess
import zipfile
from pathlib import Path

from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parents[1]
PAGES = 10


def build(work):
    backend = ROOT / "src/backend"
    for name in ("go.mod", "go.sum", "ui/file.go"):
        (work / name).parent.mkdir(exist_ok=True)
        shutil.copy(backend / name, work / name)
    shutil.copytree(backend / "internal", work / "internal")
    for name in ("server.go", "archive_test.go"):
        shutil.copy(ROOT / "perf" / name, work / name)
    front = ROOT / "src/frontend"
    subprocess.run(
        ["node", "node_modules/vite/bin/vite.js", "build", "--outDir", work / "ui/dist"],
        cwd=front,
        check=True,
        env=dict(os.environ, OHARA_BUILD_ID="perf"),
    )
    for args in (["build", "-o", "server", "."], ["test", "-c", "-o", "extract", "."]):
        subprocess.run(
            ["go", *args], cwd=work, check=True, env=dict(os.environ, GOOS="linux", CGO_ENABLED="0")
        )
    return fixtures(work)


def fixtures(work):
    rng = random.Random(827)
    output = {}
    for chapter in (1, 2):
        path = work / f"Benchmark Ch{chapter:02}.cbz"
        sizes = []
        with zipfile.ZipFile(path, "w") as archive:
            for page in range(PAGES):
                im = Image.new("L", (1200, 1800), 255)
                d = ImageDraw.Draw(im)
                for x in (40, 620):
                    for y in (40, 620, 1200):
                        d.rectangle(
                            (x, y, x + 540, y + 540),
                            fill=rng.randrange(155, 255),
                            outline=0,
                            width=6,
                        )
                        for _ in range(8):
                            d.line(
                                [rng.randint(0, 530) + v for v in (x, y, x, y)],
                                0,
                                rng.randint(1, 10),
                            )
                data = io.BytesIO()
                im.save(data, "JPEG", quality=92)
                sizes.append(data.tell())
                archive.writestr(
                    zipfile.ZipInfo(f"{page:03}.jpg"), data.getvalue(), zipfile.ZIP_DEFLATED
                )
        output[path.name] = {
            "bytes": sizes,
            "sha256": hashlib.sha256(path.read_bytes()).hexdigest(),
        }
    return output
