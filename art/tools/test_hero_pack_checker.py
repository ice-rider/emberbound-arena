"""Mutation tests for the shipped original asset pack; originals are read-only."""
import json
import os
import shutil
import tempfile
import unittest
from pathlib import Path
from PIL import Image
from check_hero_pack import inspect_candidate, verify_source, pack_budget

ROOT=Path(os.environ.get("HERO_ART_REPO",Path(__file__).resolve().parents[2]))
PROVENANCE=Path(__file__).resolve().parents[1]/"hero-template/accepted-provenance.json"
IDS=("avren","liora","veskar")


class Test(unittest.TestCase):
    def setUp(self):
        self.t=tempfile.TemporaryDirectory()
        self.release=Path(self.t.name)/"release"
        self.release.mkdir()
        shutil.copytree(ROOT/"art/battle",self.release/"art/battle")
        shutil.copytree(ROOT/"art/hero-detail",self.release/"art/hero-detail")
        self.base=self.release/"art/battle/shoal-v1"
        self.provenance=Path(self.t.name)/"provenance.json"
        shutil.copy2(PROVENANCE,self.provenance)

    def tearDown(self):
        self.t.cleanup()

    def check(self, provenance=False):
        return inspect_candidate(self.release,None,"shoal-v1",IDS,
                                 provenance=self.provenance if provenance else None)

    def manifest(self, fn):
        p=self.base/"manifest.json"
        m=json.loads(p.read_text())
        fn(m)
        p.write_text(json.dumps(m))

    def atlas(self, fn):
        p=self.base/"heroes.webp"
        a=Image.open(p).convert("RGBA")
        fn(a)
        a.save(p,lossless=True)

    def test_valid(self):
        r=self.check(True)
        self.assertEqual(r["status"],"TECHNICAL_PASS")
        self.assertTrue(r["provenance_hashes_verified"])
        self.assertFalse(r["source_masters_verified"])

    def test_id_mismatch(self):
        self.manifest(lambda m:m["heroes"].pop("avren"))
        with self.assertRaisesRegex(ValueError,"exact GD-approved"):
            self.check()

    def test_cast(self):
        self.manifest(lambda m:m["heroes"]["avren"].update(cast=[200,2]))
        with self.assertRaisesRegex(ValueError,"cast out of cell"):
            self.check()

    def test_pose_indices(self):
        self.manifest(lambda m:m["poses"].update(attack=0))
        with self.assertRaisesRegex(ValueError,"pose order"):
            self.check()

    def test_alpha_clipping(self):
        self.atlas(lambda a:a.putpixel((0,13),(255,255,255,255)))
        with self.assertRaisesRegex(ValueError,"clipped"):
            self.check()

    def test_duplicate(self):
        self.atlas(lambda a:a.paste(a.crop((0,0,96,96)),(96,0)))
        with self.assertRaisesRegex(ValueError,"duplicate frame"):
            self.check()

    def test_no_alpha_master(self):
        p=Path(self.t.name)/"bad-keys.png"
        Image.new("RGB",(1024,1024),(0,0,0)).save(p)
        with self.assertRaisesRegex(ValueError,"expected RGBA"):
            verify_source(p)

    def test_budget(self):
        p=self.base/"heroes.webp"
        with p.open("ab") as f:
            f.write(bytes(200000))
        with self.assertRaisesRegex(ValueError,"pack budget"):
            self.check()

    def test_provenance_hash_mismatch(self):
        self.manifest(lambda m:m["heroes"]["avren"].update(cast=[80,40]))
        with self.assertRaisesRegex(ValueError,"provenance bytes/hash mismatch"):
            self.check(True)

    def test_missing_source_record(self):
        m=json.loads(self.provenance.read_text())
        m["heroes"]["avren"].pop("sourceMaster")
        self.provenance.write_text(json.dumps(m))
        with self.assertRaisesRegex(ValueError,"missing provenance"):
            self.check(True)

    def test_budget_split(self):
        self.assertEqual(pack_budget(10,0),360*1024)
        self.assertEqual(pack_budget(3,3),224*1024)
        self.assertEqual(pack_budget(1,1),74*1024)


if __name__=="__main__":
    unittest.main(verbosity=2)
