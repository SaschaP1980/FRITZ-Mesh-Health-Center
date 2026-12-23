import io
import json
import subprocess
import unittest
import zipfile


class DiagnosticZipTest(unittest.TestCase):
    def test_roundtrip(self):
        for compressed in (False, True):
            with self.subTest(compressed=compressed):
                script = """
const fs=require('node:fs'),vm=require('node:vm');
const source=fs.readFileSync('internal/webui/assets/dashboard2.js','utf8');
if (!process.argv.includes('compress')) globalThis.CompressionStream=undefined;
vm.runInThisContext(source);
(async()=>{
 const blob=await fmhcDiagnosticZIP({'manifest.json':{schema_version:1},'dashboard.json':{name:'Büro-TV',ip:'192.168.178.42',text:'a'.repeat(10000)}});
 process.stdout.write(Buffer.from(await blob.arrayBuffer()));
})().catch(e=>{console.error(e);process.exit(1)});
"""
                data = subprocess.check_output(["node", "-e", script] + (["compress"] if compressed else []))
                with zipfile.ZipFile(io.BytesIO(data)) as archive:
                    self.assertIsNone(archive.testzip())
                    self.assertEqual(archive.namelist(), ["manifest.json", "dashboard.json"])
                    body = json.loads(archive.read("dashboard.json"))
                    self.assertEqual(body["name"], "Büro-TV")
                    self.assertEqual(body["ip"], "192.168.178.42")
                    self.assertEqual(body["text"], "a" * 10000)
