"""Synthetic launcher regression: substitute mount table and block-file predicate only.
No real mounts, commands on network devices, or system config changes.
"""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

SOURCE = Path(__file__).resolve().parents[1] / "packaging/openwrt/fmhc-service"
UUID = "12345678-0000-4000-8000-123456789abc"

class ServiceLauncher(unittest.TestCase):
    def test_native_guard_handoff_and_missing_stat(self):
        with tempfile.TemporaryDirectory() as root:
            p = Path(root)
            mount = p / "usb"
            release = mount / "release"
            release.mkdir(parents=True)
            (mount / "fmhc-data").mkdir()
            (release / "fmhc").write_text('#!/bin/sh\nprintf "%s\\n" "$@"\n')
            (release / "fmhc").chmod(0o700)
            (release / "fmhc.ini").touch()
            device = p / "blockdev"
            device.touch()
            mounts = p / "mounts"
            tools = p / "bin"
            tools.mkdir()
            # Record if a removed external command is ever invoked.
            badstat=tools/"stat"
            badstat.write_text('#!/bin/sh\necho STAT_INVOKED >&2\nexit 99\n')
            badstat.chmod(0o700)
            block = tools / "block"
            block.write_text('#!/bin/sh\nprintf "%s\\n" "$BLOCK_OUTPUT"\nexit "$BLOCK_RESULT"\n')
            block.chmod(0o700)
            # Only replace the host-specific mount table, path prefix and
            # block node predicate: the exact real launcher logic runs.
            script = p / "launcher"
            script.write_text(SOURCE.read_text().replace('/mnt/*',str(p)+'/*').replace('/proc/mounts',str(mounts)).replace('[ -b "$device" ]','[ -f "$device" ]'))
            valid = f"{device} {mount} ext4 rw,noatime 0 0\n"
            for name,table,output,code,ok in [
                ("valid",valid,f'{device}: UUID="{UUID}" TYPE="ext4"',0,True),
                ("missing","",f'UUID="{UUID}"',0,False),
                ("readonly",valid.replace("rw,","ro,"),f'UUID="{UUID}"',0,False),
                ("wrong_uuid",valid,'UUID="ffffffff-ffff-ffff-ffff-ffffffffffff"',0,False),
                ("empty",valid,"",0,False),
                ("failed_block",valid,f'UUID="{UUID}"',1,False),
                ("duplicate",valid+valid,f'UUID="{UUID}"',0,False),
            ]:
                with self.subTest(name=name):
                    mounts.write_text(table)
                    env=dict(os.environ,PATH=str(tools)+":"+os.environ["PATH"],BLOCK_OUTPUT=output,BLOCK_RESULT=str(code))
                    r=subprocess.run(["sh",str(script),str(mount),UUID,"release","--check"],env=env,capture_output=True,text=True,timeout=5)
                    self.assertEqual(r.returncode==0,ok,r.stderr)
                    self.assertNotIn("STAT_INVOKED",r.stderr)
                    self.assertEqual("--openwrt-service-check" in r.stdout,ok)
