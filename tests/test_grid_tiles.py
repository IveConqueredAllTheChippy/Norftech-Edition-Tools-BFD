import sys
import time
import unittest

import grid_loader as g
from test_grid import make

tiles, helper, view = (g.sub(n) for n in ("tiles", "helper", "view"))


def rows(n, **extra):
    return make([{"name": f"c/f/m{i}", **extra} for i in range(n)])


class SchedulerTests(unittest.TestCase):
    def test_in_view_first_then_the_next_screen_in_the_scroll_direction(self):
        rs = rows(100)
        s = tiles.Scheduler()
        plan = s.plan(rs, 10, 20, direction=1)
        self.assertEqual(plan.render, [r.hash for r in rs[10:30]])
        s2 = tiles.Scheduler()
        up = s2.plan(rs, 50, 60, direction=-1)
        self.assertEqual(up.render[:10], [r.hash for r in rs[50:60]])
        self.assertEqual(set(up.render[10:]), {r.hash for r in rs[40:50]})

    def test_what_scrolled_away_is_cancelled_and_not_asked_twice(self):
        rs = rows(200)
        s = tiles.Scheduler()
        first = s.plan(rs, 0, 10)
        again = s.plan(rs, 0, 10)
        self.assertEqual(again.render, [])
        far = s.plan(rs, 150, 160)
        self.assertEqual(set(far.cancel), set(first.render))
        s.forget(far.cancel)                       # the caller does this once the helper has dropped them
        self.assertTrue(all(s.info[h].state == "none" for h in far.cancel))
        self.assertEqual(s.pending, far.render)

    def test_slow_units_wait_for_a_click(self):
        rs = rows(3)
        s = tiles.Scheduler()
        s.get(rs[1].hash).slow = True
        plan = s.plan(rs, 0, 3)
        self.assertNotIn(rs[1].hash, plan.render)
        self.assertEqual(s.click_slow(rs[1].hash), [rs[1].hash])
        self.assertEqual(s.click_slow(rs[1].hash), [])

    def test_units_with_no_view_and_kits_are_never_asked_for(self):
        rs = make([{"name": "c/a", "tab": "no_view", "no_view": "no meshes"}, {"kind": "kit", "tab": "", "name": "K"},
                   {"name": "c/b", "flags": "not_readable"}, {"name": "c/ok"}])
        plan = tiles.Scheduler().plan(rs, 0, 4)
        self.assertEqual(plan.render, [rs[3].hash])

    def test_replies_set_state_and_a_timeout_makes_the_unit_slow(self):
        s = tiles.Scheduler()
        s.get("a" * 16).state = "pending"; s.pending.append("a" * 16)
        s.done({"hash": "a" * 16, "error": "timeout"})
        self.assertEqual((s.info["a" * 16].state, s.info["a" * 16].slow), ("error", True))
        s.done({"hash": "b" * 16, "png": "tiles/b.png"})
        self.assertEqual(s.info["b" * 16].state, "drawn")

    def test_make_tiles_queues_behind_the_view(self):
        rs = rows(30)
        s = tiles.Scheduler()
        self.assertEqual(s.make_tiles(rs), 30)
        self.assertEqual(s.make_tiles(rs), 0)
        batch = s.next_background(10)
        self.assertEqual(len(batch), 10)
        self.assertEqual(len(s.next_background(100)), 20)

    def test_the_queue_has_a_limit(self):
        s = tiles.Scheduler()
        rs = make([{"name": f"c/m{i}"} for i in range(tiles.QUEUE_LIMIT + 500)])
        s.make_tiles(rs)
        self.assertLessEqual(len(s.background), tiles.QUEUE_LIMIT)


class ImportSelectionTests(unittest.TestCase):
    """G-10: an armour piece is imported with the archives the catalogue lists, like the search panel's armour."""

    def test_an_armour_piece_is_imported_with_its_look_archive_alone(self):
        armour, prop, tank, bare = make([{"name": "c/arm", "tab": "armour", "archives": "aa;bb", "look_archive": "aa"},
                                         {"name": "c/prop"}, {"name": "c/tank", "tab": "vehicles", "archives": "aa", "look_archive": "aa"},
                                         {"name": "c/bare", "tab": "armour", "archives": ""}])
        self.assertEqual(tiles.import_selection(armour), (armour.hash, ("aa",)))
        self.assertEqual(tiles.import_selection(prop), (prop.hash, ()))
        self.assertEqual(tiles.import_selection(tank), (tank.hash, ()))
        self.assertEqual(tiles.import_selection(bare), (bare.hash, ()))

    def test_the_archive_count_shows_on_armour_pieces_in_several_archives_only(self):
        several, single, prop = make([{"name": "c/a", "tab": "armour", "archives": "aa;bb;cc"},
                                      {"name": "c/b", "tab": "armour", "archives": "aa"}, {"name": "c/c", "archives": "aa;bb"}])
        self.assertEqual(tiles.face(several, tiles.Info(state="drawn", png="x")).archive_count, 3)
        self.assertEqual(tiles.face(single, tiles.Info()).archive_count, 0)
        self.assertEqual(tiles.face(prop, tiles.Info()).archive_count, 0)

    def test_make_tiles_counts_what_it_kept(self):
        s = tiles.Scheduler()
        rs = make([{"name": f"c/m{i}"} for i in range(tiles.QUEUE_LIMIT + 50)])
        self.assertEqual(s.make_tiles(rs), tiles.QUEUE_LIMIT)
        self.assertEqual(len(s.background), tiles.QUEUE_LIMIT)


class FaceTests(unittest.TestCase):
    def test_faces_never_promise_more_than_the_click_gives(self):
        r = make([{"name": "c/a", "flags": "import_fault", "size": 3, "tris_visible": 1234}])[0]
        drawn = tiles.face(r, tiles.Info(state="drawn", png="x.png"))
        self.assertEqual(drawn.kind, "picture")
        self.assertIn("known to fail", drawn.badge)
        self.assertIn("3.0 · 1,234 triangles", drawn.lines[0])

    def test_error_text_is_from_a_fixed_list(self):
        self.assertEqual(tiles.error_text("blank"), tiles.ERROR_WORDS["blank"])
        self.assertEqual(tiles.error_text("<script>"), "The tile could not be drawn.")
        self.assertTrue(tiles.error_text("no-view:meshes lack positions").startswith("No picture can be drawn"))
        self.assertLess(len(tiles.error_text("no-view:" + "x" * 5000)), 200)

    def test_red_only_when_the_model_cannot_be_imported(self):
        bad = make([{"name": "c/a", "tab": "no_view", "no_view": "no meshes", "flags": "no_body"}])[0]
        ok = make([{"name": "c/b"}])[0]
        self.assertTrue(tiles.face(bad, tiles.Info()).red or tiles.face(bad, tiles.Info()).lines)
        self.assertFalse(tiles.face(ok, tiles.Info(state="error", error="blank")).red)
        nr = make([{"name": "c/c", "flags": "not_readable", "tab": "no_view", "no_view": "dev group"}])[0]
        self.assertTrue(tiles.face(nr, tiles.Info()).red)

    def test_a_partial_tile_carries_the_badge_and_an_exact_one_does_not(self):
        r = make([{"name": "c/a"}])[0]
        s = tiles.Scheduler()
        s.get(r.hash).state = "pending"; s.pending.append(r.hash)
        s.done({"hash": r.hash, "png": "tiles/x.png", "partial": True})
        self.assertEqual(tiles.face(r, s.info[r.hash]).badge, tiles.PARTIAL_BADGE)
        s.done({"hash": r.hash, "png": "tiles/x.png"})
        self.assertEqual(tiles.face(r, s.info[r.hash]).badge, "")

    def test_slow_placeholder_shows_size_and_triangles(self):
        r = make([{"name": "c/a", "size": 120, "tris_visible": 900000}])[0]
        f = tiles.face(r, tiles.Info(slow=True))
        self.assertEqual(f.kind, "placeholder")
        self.assertIn("900,000 triangles", f.lines[0])
        self.assertIn("click", " ".join(f.lines))
        self.assertNotIn("click", " ".join(tiles.face(r, tiles.Info(slow=True, asked=True)).lines))


class HelperTests(unittest.TestCase):
    def client(self, clock=time.monotonic):
        return helper.HelperClient([sys.executable, "-I", str(g.ROOT / "tests" / "fake_helper.py")], clock=clock)

    def wait(self, c, want, timeout=5):
        got, end = [], time.time() + timeout
        while len(got) < want and time.time() < end:
            got += c.take()[0]
            time.sleep(0.02)
        return got

    def test_render_round_trip(self):
        c = self.client()
        try:
            c.render(["00000000000000a1", "00000000000000a9"])
            got = {t["hash"]: t for t in self.wait(c, 2)}
            self.assertEqual(got["00000000000000a1"]["png"], "tiles/00000000000000a1.png")
            self.assertEqual(got["00000000000000a9"]["error"], "blank")
        finally:
            c.stop()

    def test_a_helper_that_dies_marks_what_it_was_drawing_as_panic(self):
        c = self.client()
        try:
            c.render(["00000000000000a8"])
            got = self.wait(c, 1)
            self.assertEqual(got, [{"hash": "00000000000000a8", "error": "panic"}])
        finally:
            c.stop()

    def test_restart_at_most_once_a_minute(self):
        now = [1000.0]
        c = self.client(clock=lambda: now[0])
        c.start(); c.render(["00000000000000a8"]); self.wait(c, 1)
        deadline = time.time() + 5
        while c.alive() and time.time() < deadline:
            time.sleep(0.02)
        now[0] += 10
        self.assertFalse(c.start())              # too soon
        now[0] += 60
        self.assertTrue(c.start())
        c.stop()

    def test_a_slow_unit_is_reported_not_drawn_and_a_click_asks_for_it(self):
        s = tiles.Scheduler()
        h = "00000000000000a7"
        s.get(h).state = "pending"; s.pending.append(h)
        s.done({"hash": h, "slow": True})
        self.assertEqual((s.info[h].state, s.info[h].slow), ("none", True))
        self.assertEqual(s.click_slow(h), [h])

    def test_a_refused_request_gives_its_units_the_helpers_word(self):
        c = self.client()
        try:
            c.render(["bad"])
            got = self.wait(c, 1)
            self.assertEqual(got, [{"hash": "bad", "error": "bad-hash"}])
        finally:
            c.stop()

    def test_cancel_names_the_requests_that_hold_the_units(self):
        c = self.client()
        try:
            c.start()
            rid = c.render(["00000000000000a1", "00000000000000a2"])
            with c._lock:
                c.inflight[rid] = ["00000000000000a1", "00000000000000a2"]   # still in flight, as a slow draw would be
            affected = c.cancel_units(["00000000000000a2"])
            self.assertEqual(set(affected), {"00000000000000a1", "00000000000000a2"})
            self.assertEqual(c.cancel_units(["ffffffffffffffff"]), [])
        finally:
            c.stop()

    def test_on_windows_the_helper_gets_no_console_window_and_elsewhere_no_extra_options(self):
        """G-12: a console program started from Blender would open its own window for the whole session."""
        import io
        seen = []

        class P:
            stdout, stdin = io.StringIO(""), io.StringIO()
            def poll(self): return None

        def popen(*args, **kwargs):
            seen.append(kwargs)
            return P()
        helper.HelperClient(["x"], popen=popen, windows=True).start()
        helper.HelperClient(["x"], popen=popen, windows=False).start()
        self.assertEqual(seen[0]["creationflags"], 0x08000000)
        self.assertNotIn("creationflags", seen[1])

    def test_unstartable_helper_is_an_error_not_a_crash(self):
        c = helper.HelperClient(["/nonexistent/sdk-tiles"])
        with self.assertRaises(helper.HelperError):
            c.render(["00000000000000a1"])
        self.assertIn("could not be started", c.last_error)

    def test_oversized_request_is_refused_before_sending(self):
        c = self.client()
        try:
            with self.assertRaises(helper.HelperError):
                c.render(["a" * 16] * 70000)
        finally:
            c.stop()

    def test_garbage_from_the_helper_is_ignored(self):
        import io

        class P:
            stdout = io.StringIO("not json\n[1,2]\n" + '{"id": 1, "ok": true, "tiles": [{"hash": "' + "a" * 16 + '", "png": "p"}, 5]}\n')
            stdin = io.StringIO()
            def poll(self): return None
        c = helper.HelperClient(["x"], popen=lambda *a, **k: P())
        c.start()
        deadline = time.time() + 2
        out = []
        while not out and time.time() < deadline:
            out = c.take()[0]; time.sleep(0.02)
        self.assertEqual(out, [{"hash": "a" * 16, "png": "p"}])


if __name__ == "__main__":
    unittest.main()
