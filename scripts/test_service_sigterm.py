"""Real Linux subprocess signal/exit regression against a built native executable."""
import os
import pathlib
import select
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import time

def main():
    source=pathlib.Path(sys.argv[1]).resolve()
    with tempfile.TemporaryDirectory() as tmp:
        root=pathlib.Path(tmp)
        bin=root/"fmhc"
        shutil.copy2(source,bin)
        data=root/"data"
        sock=socket.socket()
        sock.bind(("127.0.0.1",0))
        port=sock.getsockname()[1]
        sock.close()
        (root/"fmhc.ini").write_text(f"[Server]\nLocalhostOnly=true\nPort={port}\n")
        subprocess.run([str(bin),"--data-dir",str(data),"--init-lan","--password","synthetic"],check=True,capture_output=True)
        for marker in (b"FMHC_STARTUP=history_v1_validation",b"FMHC_STARTUP=ready",b"FMHC_STARTUP=ready"):
            proc=subprocess.Popen([str(bin),"--no-browser","--data-dir",str(data)],stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
            output=b""
            try:
                end=time.monotonic()+10
                while marker not in output and time.monotonic()<end:
                    if select.select([proc.stdout],[],[],0.1)[0]:
                        chunk=os.read(proc.stdout.fileno(),4096)
                        if not chunk:break
                        output+=chunk
                assert marker in output,output
                start=time.monotonic()
                proc.send_signal(signal.SIGTERM)
                tail,_=proc.communicate(timeout=10)
                output+=tail
                assert proc.returncode==0 and b"FMHC_SHUTDOWN=PASS" in output,output
                print(f"SIGTERM {marker.decode()} PASS {time.monotonic()-start:.3f}s")
            finally:
                if proc.poll() is None:proc.kill();proc.wait()
        assert (data/"http-auth-v1/admin.json").is_file()
    print("FMHC_NATIVE_SIGTERM=PASS")
if __name__=="__main__":
    main()
