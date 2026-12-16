import io
import json
import random
import unittest

import grid_loader as g

catalogue, view, tree, query, prefs, tiles = (g.sub(n) for n in ("catalogue", "view", "tree", "query", "prefs", "tiles"))
import json
import tempfile
from pathlib import Path

HEADER = ("hash,kind,name,size,side2,side3,tris_total,tris_visible,detail,meshes,meshes_unknown_name,lods,folder,tab,"
          "flags,reason,archives,first_seen,changed,header_extent,no_view,shown_meshes,tris_shown,group,look_archive")


def make(rows):
    """rows: dicts with the few fields a test cares about."""
    cols = HEADER.split(",")
    lines = [HEADER]
    for i, r in enumerate(rows):
        base = {"hash": f"{i + 1:016x}", "kind": "unit", "name": "", "size": "1", "side2": "1", "side3": "1",
                "tris_total": "100", "tris_visible": "100", "detail": "1", "meshes": "1", "meshes_unknown_name": "0",
                "lods": "1", "folder": "", "tab": "units", "flags": "", "reason": "", "archives": "aa", "first_seen": "",
                "changed": "", "header_extent": "1", "no_view": "", "shown_meshes": "", "tris_shown": "", "group": "props", "look_archive": ""}
        base.update({k: str(v) for k, v in r.items()})
        if base["name"] and not base["folder"]:
            base["folder"] = base["name"].rsplit("/", 1)[0] if "/" in base["name"] else ""
        lines.append(",".join(f'"{base[c]}"' for c in cols))
    return catalogue.read_rows(io.StringIO("\n".join(lines) + "\n"))


class CatalogueTests(unittest.TestCase):
    def test_bad_hash_rows_are_dropped_and_numbers_survive_garbage(self):
        rows = make([{"name": "a/b"}])
        text = HEADER + '\nnot-a-hash,unit,x,1,1,1,1,1,1,1,0,1,,units,,,aa,,,1,,,,props\n../../etc,unit,x,1,1,1,1,1,1,1,0,1,,units,,,,,,1,,,,\n'
        self.assertEqual(catalogue.read_rows(io.StringIO(text)), [])
        junk = HEADER + "\n" + "0" * 16 + ",unit,x,abc,1,1,xyz,1,1,1,0,1,,units,,,aa,,,nan?,,,,props\n"
        row = catalogue.read_rows(io.StringIO(junk))[0]
        self.assertEqual((row.size, row.tris_total), (0, 0))
        self.assertEqual(len(rows), 1)

    def test_import_meshes_are_read_and_missing_column_is_empty(self):
        text = HEADER + ",import_meshes\n" + '"' + '","'.join(["0" * 15 + "1", "unit", "a/b"] + ["1"] * 9 + ["", "units", "", "", "aa", "", "", "1", "", "", "", "props", "aa", "g_body;g_arm#3"]) + '"\n'
        row = catalogue.read_rows(io.StringIO(text))[0]
        self.assertEqual(row.import_meshes, ("g_body", "g_arm#3"))
        self.assertEqual(row.look_archive, "aa")
        self.assertEqual(make([{"name": "a/b"}])[0].import_meshes, ())

    def test_fixture_loads(self):
        rows = catalogue.load(g.FIXTURE)
        self.assertGreater(len(rows), 1000)
        self.assertTrue(all(isinstance(r.flags, frozenset) for r in rows))


class CatalogueOnDiskTests(unittest.TestCase):
    """G-5: a catalogue on disk is reused only if it is whole and in this add-on's format."""

    def write(self, rows, meta, truncate=False):
        folder = Path(tempfile.mkdtemp(prefix="cat-"))
        text = g.FIXTURE.read_text(encoding="utf-8").splitlines(keepends=True)[: rows + 1]
        csv_path, json_path = folder / "c.csv", folder / "c.json"
        csv_path.write_text("".join(text), encoding="utf-8")
        if meta is not None:
            json_path.write_text(json.dumps(meta), encoding="utf-8")
        if truncate:
            csv_path.write_text("".join(text)[:-40], encoding="utf-8")
        return csv_path, json_path

    def test_whole_catalogue_of_this_format_is_reused(self):
        self.assertTrue(catalogue.valid(*self.write(20, {"format": catalogue.FORMAT, "rows": 20})))

    def test_wrong_format_wrong_count_cut_short_or_no_json_are_rebuilt(self):
        self.assertFalse(catalogue.valid(*self.write(20, {"format": catalogue.FORMAT + 1, "rows": 20})))
        self.assertFalse(catalogue.valid(*self.write(20, {"format": catalogue.FORMAT, "rows": 21})))
        self.assertFalse(catalogue.valid(*self.write(20, {"format": catalogue.FORMAT, "rows": 20}, truncate=True)))
        self.assertFalse(catalogue.valid(*self.write(20, None)))
        self.assertFalse(catalogue.valid(*self.write(20, {"format": catalogue.FORMAT})))
        self.assertFalse(catalogue.valid(Path("/nonexistent/a.csv"), Path("/nonexistent/a.json")))

    def test_the_formats_agree(self):
        self.assertEqual(catalogue.FORMAT, 8)


class TabTests(unittest.TestCase):
    def test_every_model_is_in_all_and_in_exactly_one_category_tab(self):
        rows = catalogue.load(g.FIXTURE)
        state = view.State(tab="all")
        self.assertEqual(len(view.select(rows, state)), len(rows))
        counts = view.tab_counts(rows, view.State())
        units = [r for r in rows if r.kind == "unit"]
        self.assertEqual(sum(counts[t] for t in view.TABS), len(units))
        self.assertEqual(counts["all"], len(rows))

    def test_slider_moves_units_between_units_and_buildings_only(self):
        rows = make([{"name": "c/a", "header_extent": 10}, {"name": "c/b", "header_extent": 30},
                     {"name": "c/lvl", "tab": "levels", "header_extent": 500},
                     {"name": "c/buildings/x", "header_extent": 1}, {"name": "c/ar", "tab": "armour", "header_extent": 900}])
        at = lambda v: {r.name: view.effective_tab(r, v) for r in rows}
        self.assertEqual(at(20)["c/a"], "units")
        self.assertEqual(at(20)["c/b"], "buildings")
        self.assertEqual(at(5)["c/a"], "buildings")
        self.assertEqual(at(100)["c/b"], "units")
        for v in (5, 20, 200):
            self.assertEqual(at(v)["c/lvl"], "levels")
            self.assertEqual(at(v)["c/ar"], "armour")
            self.assertEqual(at(v)["c/buildings/x"], "buildings")

    def test_count_of_buildings_falls_when_the_slider_rises(self):
        rows = catalogue.load(g.FIXTURE)
        low = view.tab_counts(rows, view.State(large_from=20))["buildings"]
        high = view.tab_counts(rows, view.State(large_from=100))["buildings"]
        self.assertGreater(low, high)

    def test_slider_value_is_clamped(self):
        for bad, want in ((0, 5.0), (1e9, 200.0), ("x", 20.0), (float("nan"), 20.0), (None, 20.0), (50, 50.0)):
            self.assertEqual(view.clamp_large(bad), want)

    def test_kits_are_in_all_only(self):
        rows = make([{"kind": "kit", "tab": "", "name": "Kit A"}, {"name": "c/a"}])
        counts = view.tab_counts(rows, view.State())
        self.assertEqual((counts["all"], counts["units"], counts["armour"]), (2, 1, 0))


class FilterSortTests(unittest.TestCase):
    def setUp(self):
        self.rows = make([
            {"name": "content/fac_helldivers/x/alpha", "tris_total": 500, "tris_visible": 400, "size": 3, "header_extent": 3, "group": "props"},
            {"name": "content/env_ship/x/beta", "tris_total": 50, "tris_visible": 40, "size": 30, "header_extent": 3000, "group": "nature"},
            {"name": "", "tris_total": 9000, "tris_visible": 8000, "size": 1, "header_extent": 1, "archives": "bb"},
            {"name": "content/planet_desert_sandy/x/gamma", "tris_total": 7, "tris_visible": 7, "size": 0.2, "header_extent": 0.2, "tab": "no_view", "no_view": "no meshes"},
        ])

    def names(self, **kw):
        return [r.label for r in view.select(self.rows, view.State(**kw))]

    def test_named_only_and_hide_no_preview(self):
        self.assertIn(self.rows[2].hash, self.names(tab="all", named_only=False))
        self.assertNotIn(self.rows[2].hash, self.names(tab="all", named_only=True))
        self.assertNotIn("gamma", self.names(tab="all", hide_no_preview=True))
        self.assertIn("gamma", self.names(tab="no_view", hide_no_preview=True))   # the filter does not empty its own tab

    def test_facets_and_a_token_are_the_same_tick(self):
        ticked = view.select(self.rows, view.State(tab="all", facets={"group": {"nature"}}))
        typed = view.select(self.rows, view.State(tab="all", search="group:nature"))
        self.assertEqual([r.hash for r in ticked], [r.hash for r in typed])
        self.assertEqual([r.label for r in typed], ["beta"])
        a = view.select(self.rows, view.State(tab="all", facets={"archive": {"bb"}}))
        b = view.select(self.rows, view.State(tab="all", search="archive:bb"))
        self.assertEqual([r.hash for r in a], [r.hash for r in b])

    def test_faction_biome_and_bands(self):
        v = view.facet_values(self.rows[0])
        self.assertEqual(v["faction"], "helldivers")
        self.assertEqual(view.facet_values(self.rows[3])["biome"], "desert_sandy")
        self.assertEqual(v["size_band"], "2 to 10")
        self.assertEqual(v["tris_band"], "under 1k")

    def test_sorts_with_a_second_key(self):
        tris = self.names(tab="all", sort="all_triangles", descending=True)
        self.assertEqual(tris[0], self.rows[2].hash)         # the unnamed one has the most
        size = self.names(tab="all", sort="size")
        self.assertEqual(size[0], "gamma")
        mismatch = self.names(tab="all", sort="size_mismatch", descending=True)
        self.assertEqual(mismatch[0], "beta")                # header box 100 times the size
        ties = make([{"name": "a/z", "tris_total": 5}, {"name": "a/b", "tris_total": 5}, {"name": "a/c", "tris_total": 1}])
        out = [r.label for r in view.select(ties, view.State(tab="all", sort="all_triangles", sort2="name"))]
        self.assertEqual(out, ["c", "b", "z"])

    def test_armour_filter(self):
        rows = make([{"name": "c/a", "tab": "armour"}, {"name": "c/b"}])
        self.assertEqual([r.label for r in view.select(rows, view.State(tab="all", armour="only"))], ["a"])
        self.assertEqual([r.label for r in view.select(rows, view.State(tab="all", armour="none"))], ["b"])

    def test_levels_get_origin_and_footprint(self):
        rows = make([{"name": "c/terrain_units/cy_city_54x54m_01", "tab": "levels"}, {"name": "c/terrain_units/bug_nest_16m_02", "tab": "levels"}])
        a, b = (view.facet_values(r) for r in rows)
        self.assertEqual((a["origin"], a["footprint"]), ("cy", "54x54m"))
        self.assertEqual((b["origin"], b["footprint"]), ("bug", "16x16m"))
        self.assertNotIn("origin", view.facet_values(make([{"name": "c/a"}])[0]))

    def test_new_and_changed_tab(self):
        rows = make([{"name": "c/a", "changed": "new"}, {"name": "c/b"}])
        self.assertEqual([r.label for r in view.select(rows, view.State(tab="new"))], ["a"])
        self.assertEqual([r.label for r in view.select(rows, view.State(tab="all", search="new:"))], ["a"])

    def test_pinned_and_recent_tab_lists_pinned_first(self):
        rows = make([{"name": "c/a"}, {"name": "c/b"}, {"name": "c/c"}])
        out = view.select(rows, view.State(tab="pinned"), pinned=[rows[2].hash], recent=[rows[0].hash])
        self.assertEqual([r.label for r in out], ["c", "a"])


class SearchTests(unittest.TestCase):
    def setUp(self):
        self.rows = make([
            {"name": "content/objectives/obj_cyborgs/cyborg_organic_assembly_site/cyborg_organic_assembly_site"},
            {"name": "content/fac_helldivers/vehicles/tank/tank"},
            {"name": "content/env/props/generic_debris_small_010"},
            {"name": "content/env/props/barrel", "tab": "buildings", "header_extent": 50},
            {"name": "content/env/tank_trap_props/crate"},
        ])

    def find(self, text, tab="all"):
        return [r.label for r in view.select(self.rows, view.State(tab=tab, search=text))]

    def test_name_then_path_then_hash(self):
        out = self.find("tank")
        self.assertEqual(out[0], "tank")                    # last part first
        self.assertIn("crate", out)                          # path match after it
        self.assertEqual(out.index("crate"), 1)
        first = self.rows[1].hash
        self.assertEqual(self.find(first[-6:]), ["tank"])    # hash fragment

    def test_exclusion_and_stems_and_word_order(self):
        self.assertNotIn("generic_debris_small_010", self.find("props -debris"))
        self.assertEqual(self.find("organic assembler")[0], "cyborg_organic_assembly_site")
        self.assertEqual(self.find("assembly organic")[0], "cyborg_organic_assembly_site")
        self.assertEqual(self.find("debris props")[0], "generic_debris_small_010")

    def test_an_underscored_word_is_searched_as_its_parts(self):
        self.assertEqual(self.find("organic_assembly")[0], "cyborg_organic_assembly_site")
        self.assertEqual(self.find("generic_debris_small")[0], "generic_debris_small_010")
        self.assertNotIn("generic_debris_small_010", self.find("props -generic_debris"))

    def test_every_word_must_match(self):
        self.assertEqual(self.find("tank zzzzzz"), [])

    def test_tokens(self):
        self.assertEqual(self.find("tab:buildings"), ["barrel"])
        self.assertEqual(self.find("folder:vehicles"), ["tank"])
        rows = make([{"name": "c/big", "size": 150, "tris_total": 90000}, {"name": "c/small", "size": 1, "tris_total": 10}])
        s = lambda t: [r.label for r in view.select(rows, view.State(tab="all", search=t))]
        self.assertEqual(s("size:>100"), ["big"])
        self.assertEqual(s("tris:<5000"), ["small"])
        self.assertEqual(s("size:>=1 tris:<=10"), ["small"])
        self.assertEqual(s("unnamed:"), [])

    def test_a_bad_token_is_reported_not_dropped(self):
        parsed = query.parse("size:big tank")
        self.assertEqual(parsed.bad_tokens, ["size:big"])
        self.assertEqual(parsed.words, ["tank"])

    def test_counts_by_tab_follow_the_search(self):
        counts = view.tab_counts(self.rows, view.State(search="tank"))
        self.assertEqual(counts["all"], 2)
        self.assertEqual(counts["buildings"], 0)

    def test_hostile_text_does_not_crash(self):
        for text in ("-", "::::", "size:>", "tab:", "a" * 100000, "\x00\x01", "%s %n", "../../x"):
            view.select(self.rows, view.State(tab="all", search=text))


class TreeTests(unittest.TestCase):
    def test_chains_join_small_folders_fold_and_unnamed_groups(self):
        rows = make(
            [{"name": f"content/a/b/c/item{i}", "folder": "content/a/b/c"} for i in range(8)] +
            [{"name": f"content/a/x/y{i}", "folder": "content/a/x"} for i in range(2)] +      # under 5 in all: folds up
            [{"name": f"content/a/z/item{i}", "folder": "content/a/z"} for i in range(6)])
        t = tree.build(rows)
        labels = [c.label for c in t.children]
        self.assertEqual(len(labels), 1)                     # chain content/a joins into one node
        a = t.children[0]
        self.assertTrue(a.label.startswith("a"))
        names = {c.label for c in a.children}
        self.assertEqual(len(a.rows), 2)                     # the small x folder folded up into a
        self.assertTrue(any("c" in n for n in names))
        self.assertEqual(a.total if a.total else 0, 16)

    def test_big_leaf_splits_by_first_word(self):
        rows = make([{"name": f"content/p/{w}_{i}", "folder": "content/p"} for w in ("cy", "il", "gen") for i in range(90)])
        t = tree.build(rows)
        node = t.children[0] if t.children else t
        leaves = [c for c in node.children]
        self.assertEqual(sorted(c.label for c in leaves), ["cy", "gen", "il"])
        self.assertTrue(all(len(c.rows) <= tree.SPLIT_ABOVE for c in leaves))

    def test_unnamed_folder_by_archive_with_probably_near(self):
        named = make([{"name": f"content/env/cities/n{i}", "folder": "content/env/cities", "archives": "aaaa"} for i in range(10)])
        unnamed = make([{"name": "", "archives": "aaaa"}, {"name": "", "archives": "aaaa"}, {"name": "", "archives": "cccc"}])
        t = tree.build(named + unnamed, all_rows=named + unnamed)
        folder = t.find((tree.UNNAMED,))
        self.assertEqual([c.label for c in folder.children], ["aaaa", "cccc"])
        self.assertTrue(folder.children[0].note.startswith("Probably near: content/env/cities"))
        self.assertEqual(folder.children[1].note, "")

    def test_on_the_sample_named_models_are_near_their_tab_and_no_folder_is_a_wall(self):
        """Aim 2 (three clicks) holds in every tab but Levels, whose own facets (origin, footprint) find a stamp;
        Levels is held to five. Aim 3: no shown folder over 200."""
        rows = [r for r in catalogue.load(g.FIXTURE) if r.kind == "unit"]
        for tab in view.TABS:
            tab_rows = view.select(rows, view.State(tab=tab))
            t = tree.build(tab_rows, all_rows=rows)
            for row in (r for r in tab_rows if r.named):
                self.assertLessEqual(tree.clicks_to(t, row), 5 if tab == "levels" else 3, (tab, row.name))
            nodes, deepest, sizes = tree.depth_and_sizes(t)
            self.assertTrue(all(s <= tree.SPLIT_ABOVE for s in sizes), tab)


class OpenEveryFolderTests(unittest.TestCase):
    """G-17: a compacted folder ("a / b") is one node; opening it must find it, and its breadcrumb must lead back."""

    def test_a_compacted_folder_is_found_and_has_a_chain(self):
        rows = make([{"name": f"content/a/b/c/item{i}", "folder": "content/a/b/c"} for i in range(8)] +
                    [{"name": f"content/a/z/item{i}", "folder": "content/a/z"} for i in range(8)])
        root = tree.build(rows)
        top = root.children[0]
        joined = next(c for c in top.children if " / " in c.label)   # "b / c": two folders in one node
        self.assertIs(root.find(joined.path), joined)
        self.assertEqual([n.path for n in root.chain(joined.path)], [top.path, joined.path])
        self.assertIsNone(root.find(("nothing",)))
        self.assertEqual(root.chain(()), [])

    def test_every_folder_of_every_tab_opens_and_every_row_can_be_reached(self):
        rows = catalogue.load(g.FIXTURE)
        units = [r for r in rows if r.kind == "unit"]
        for tab in view.TABS:
            tab_rows = view.select(units, view.State(tab=tab))
            root = tree.build(tab_rows, all_rows=units)
            reached, stack = set(), [root]
            while stack:
                node = stack.pop()
                found = root.find(node.path)
                self.assertIs(found, node, (tab, node.path))
                chain = root.chain(node.path)
                self.assertTrue(not chain or chain[-1] is node)
                reached.update(r.hash for r in node.rows)
                stack.extend(node.children)
            self.assertEqual(reached, {r.hash for r in tab_rows}, f"rows of {tab} cannot all be reached by folder")


class PrefsTests(unittest.TestCase):
    def test_recent_is_fifty_unique_newest_first(self):
        p = prefs.Prefs()
        for i in range(70):
            p.imported(f"{i:016x}")
        p.imported(f"{69:016x}")
        p.imported(f"{30:016x}")
        self.assertEqual(len(p.recent), 50)
        self.assertEqual(p.recent[0], f"{30:016x}")
        self.assertEqual(len(set(p.recent)), 50)

    def test_pin_toggles(self):
        p = prefs.Prefs()
        p.toggle_pin("a" * 16); p.toggle_pin("b" * 16)
        self.assertEqual(p.pinned, ["b" * 16, "a" * 16])
        p.toggle_pin("a" * 16)
        self.assertEqual(p.pinned, ["b" * 16])

    def test_round_trip_and_hostile_input(self):
        p = prefs.Prefs(["a" * 16], ["kit-0123abcd"])
        self.assertEqual(prefs.Prefs.from_json(p.to_json()).__dict__, p.__dict__)
        for bad in ("", "not json", "[]", '{"pinned": "x"}', '{"pinned": ["../../etc/passwd", 5, null, "A" ], "recent": {"a": 1}}', "null", "7"):
            q = prefs.Prefs.from_json(bad)
            self.assertEqual((q.pinned, q.recent), ([], []))

    def test_siblings(self):
        rows = make([{"name": "c/f/a", "folder": "c/f"}, {"name": "c/f/b", "folder": "c/f"}, {"name": "c/g/c", "folder": "c/g"}])
        self.assertEqual([r.label for r in prefs.siblings(rows, rows[0])], ["b"])


if __name__ == "__main__":
    unittest.main()
