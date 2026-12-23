"""Rising Kit 맥 아이콘(PNG)으로 윈도우 .ico 를 만든다 (PNG 를 그대로 담는 ICO, Vista 이상)."""
import struct, subprocess, sys, tempfile, os
src, out = sys.argv[1], sys.argv[2]
sizes = [16, 24, 32, 48, 64, 256]
blobs = []
with tempfile.TemporaryDirectory() as d:
    for s in sizes:
        p = os.path.join(d, f"{s}.png")
        subprocess.run(["sips", "-z", str(s), str(s), src, "--out", p], check=True, capture_output=True)
        blobs.append(open(p, "rb").read())
head = struct.pack("<HHH", 0, 1, len(sizes))
offset = 6 + 16 * len(sizes)
entries = b""
for s, b in zip(sizes, blobs):
    entries += struct.pack("<BBBBHHII", s % 256, s % 256, 0, 0, 1, 32, len(b), offset)
    offset += len(b)
open(out, "wb").write(head + entries + b"".join(blobs))
