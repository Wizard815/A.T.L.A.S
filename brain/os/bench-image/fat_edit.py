"""Edits the Pi image's boot partition (FAT) with pyfatfs, no mount needed.

    python fat_edit.py /dev/loopN ATLAS-BENCH.txt

pyfatfs can't overwrite a file in place, so each file is removed and
written again.
"""
import sys

from pyfatfs.PyFatFS import PyFatFS


def put(f, path, text):
    if f.exists(path):
        f.remove(path)
    f.writetext(path, text)


def main(dev, readme):
    f = PyFatFS(dev)
    c = f.readtext("/cmdline.txt").strip()
    if "consoleblank=0" not in c:
        # No serial console on the bridge's UART; keep HDMI on.
        c = c.replace("console=serial0,115200 ", "") + " quiet loglevel=3 consoleblank=0"
    put(f, "/cmdline.txt", c + "\n")

    cfg = f.readtext("/config.txt")
    if "Atlas bench" not in cfg:
        cfg = cfg.rstrip("\n") + (
            "\n# Atlas bench: UART to the bridge ESP on GPIO14/15, awake pin on GPIO23\n"
            "enable_uart=1\n"
            "dtoverlay=miniuart-bt\n"
            "dtoverlay=gpio-poweroff,gpiopin=23,active_low=1\n"
        )
    put(f, "/config.txt", cfg)

    u = f.readtext("/user-data")
    if "atlas-bench" not in u:
        u = u.replace("#cloud-config\n", "#cloud-config\n\n# Atlas bench\nhostname: atlas-bench\n", 1)
    put(f, "/user-data", u)

    put(f, "/ATLAS-BENCH.txt", open(readme).read())
    f.close()

    f = PyFatFS(dev)
    for p in ("/cmdline.txt", "/config.txt", "/user-data", "/ATLAS-BENCH.txt"):
        assert f.readtext(p), p + " is empty"
    print(f.readtext("/cmdline.txt").strip())
    f.close()


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
