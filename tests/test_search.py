import importlib.util
from pathlib import Path
import sys
import unittest


spec = importlib.util.spec_from_file_location(
    "norftech_search", Path(__file__).resolve().parents[1] / "addon" / "search.py"
)
search = importlib.util.module_from_spec(spec)
sys.modules[spec.name] = search
spec.loader.exec_module(search)


class SearchTests(unittest.TestCase):
    def setUp(self):
        self.archive = "0123456789abcdef"
        self.unit = "aaaaaaaaaaaaaaaa"
        self.other_unit = "ffffffffffffffff"
        self.texture = "bbbbbbbbbbbbbbbb"
        self.index = search.Index({
            "format": 2, "fingerprint": "a" * 64,
            "types": ["unit", "texture"], "type_hashes": ["unit-hash", "texture-hash"],
            "dropped": {"armour_kits": 1}, "failed_tables": ["test-table"],
            "archives": [self.archive, "fffffffffffffffe"],
            "files": [
                [self.unit, 0, [], [0]], [self.texture, 1, [], [0]],
                [self.other_unit, 0, [], [1]],
                *[[f"{i:016x}", 1, [], [0]] for i in range(200)],
            ],
            "names": {self.unit: "vehicles/FRV", self.other_unit: "markers/FRV"},
            "groups": [{
                "kind": "armour_set", "source": "embedded", "kits": [{
                    "archive": self.archive, "name": "B-01 Tactical", "type": "Armor",
                    "pieces": [
                        {"unit": search.ZERO, "body": "any"},
                        {"unit": self.unit, "body": "any"},
                        {"unit": self.texture, "body": "slim"},
                        {"unit": self.unit, "body": "slim"},
                    ],
                }],
            }],
        })

    def test_hash_path_and_archive_terms(self):
        for query in ("0xAAAAAAAAAAAAAAAA", "vehicles/FRV", f"unit {self.archive}"):
            with self.subTest(query=query):
                rows = self.index.query(query, "models")
                self.assertEqual([row.hash for row in rows], [self.unit])

    def test_no_row_limit(self):
        self.assertEqual(len(self.index.query("texture", "all")), 201)
        self.assertEqual(len(self.index.query("", "all")), 203)

    def test_armour_row_filters_body_and_keeps_piece_order(self):
        (kit,) = self.index.query("b-01", "armour")
        self.assertEqual(kit.units("stocky"), self.unit)
        self.assertEqual(kit.units("slim"), f"{self.unit},{self.texture}")
        self.assertTrue(self.index.embedded)
        self.assertEqual(self.index.dropped, 1)

    def test_armour_kind_is_searchable_and_sorted(self):
        rows = self.index.rows["armour"]
        kit = rows[0].kit
        data = {
            "format": 2, "fingerprint": "", "types": [], "type_hashes": [],
            "dropped": {"armour_kits": 0}, "failed_tables": [], "archives": [],
            "files": [], "names": {},
            "groups": [{"kind": "armour_set", "source": "stock", "kits": [
                {**kit, "id": 10, "type": "Cape"},
                {**kit, "id": 11, "type": "Helmet"},
                {**kit, "id": 12},
                {**kit, "id": 13, "name": "TR-7 Ambassador of the Brand"},
                {**kit, "id": 14},
            ]}],
        }
        index = search.Index(data)
        self.assertEqual([row.label for row in index.query("B-01", "armour")], [
            "Armour · B-01 Tactical (12)", "Armour · B-01 Tactical (14)",
            "Helmet · B-01 Tactical", "Cape · B-01 Tactical",
        ])
        self.assertEqual([row.kit["id"] for row in index.query("B-01 helmet", "armour")], [11])
        self.assertEqual([row.kit["id"] for row in index.query("B-01 armour", "armour")], [12, 14])
        (ambassador,) = index.query("13", "armour")
        self.assertEqual(ambassador.label, "Armour · TR-7 Ambassador of the Brand")
        (cape,) = index.query("B-01 Cape", "armour")
        self.assertEqual(index.import_selection(cape, "all", True, True), ("", ()))

    def test_shared_leaf_names_include_the_folder(self):
        rows = self.index.query("frv", "models")
        self.assertEqual([row.label for row in rows], ["FRV (vehicles)", "FRV (markers)"])

    def test_kit_import_uses_cape_toggle_and_appends_helmet_archive(self):
        armour = search.Row(self.archive, "armour", "", "", (self.archive,), {
            "type": "Armor", "helmet": 4, "pieces": [
                {"unit": self.texture, "slot": "cape", "body": "any"},
                {"unit": self.unit, "slot": "torso", "body": "stocky"},
            ],
        })
        helmet = search.Row("dddddddddddddddd", "armour", "", "", ("eeeeeeeeeeeeeeee",), {
            "type": "Helmet", "pieces": [
                {"unit": "cccccccccccccccc", "slot": "head", "body": "slim"},
                {"unit": "dddddddddddddddd", "slot": "cape", "body": "any"},
            ],
        })
        self.index.kits[4] = helmet
        self.assertEqual(self.index.import_selection(armour, "stocky", True, False),
                         (self.unit + ",cccccccccccccccc", (self.archive, "eeeeeeeeeeeeeeee")))
        self.assertEqual(self.index.import_selection(armour, "stocky", False, True),
                         (self.texture + "," + self.unit, (self.archive,)))
        self.assertEqual(self.index.import_selection(armour, "stocky", True, True),
                         (f"{self.texture},{self.unit},cccccccccccccccc,dddddddddddddddd",
                          (self.archive, "eeeeeeeeeeeeeeee")))
        self.assertEqual(self.index.import_selection(helmet, "all", True, False),
                         ("cccccccccccccccc", helmet.archives))
        self.assertEqual(self.index.import_selection(armour, "slim", True, False), ("", ()))


def small_index(kits=()):
    types = ["unit", "texture", "material"]
    files, names = [], {}
    for i in range(30):
        kind = i % 3
        files.append([f"{i + 1:016x}", kind, [], [0]])
        if i % 2 == 0:
            names[f"{i + 1:016x}"] = f"folder{i % 4}/Name{i:02d}"
    kits = [{"archive": f"{i:016x}", "id": number, "name": name, "type": kind, "pieces": []}
            for i, (number, name, kind) in enumerate(kits, 100)]
    return search.Index({
        "format": 2, "fingerprint": "", "types": types, "type_hashes": ["u", "t", "m"],
        "dropped": {"armour_kits": 0}, "failed_tables": [], "archives": ["0" * 16],
        "files": files, "names": names,
        "groups": [{"kind": "armour_set", "source": "stock", "kits": kits}],
    })


class BrowseTests(unittest.TestCase):
    def setUp(self):
        self.index = small_index([(117, "A", "Armor"), (1170, "B", "Helmet"), (2117, "C", "Cape"),
                                  (3256958, "D", "Armor"), (11, "E", "Helmet")])
        # Units are files 1, 4, 7, ... ; patch the first two of them.
        self.changes = {(f"{1:016x}", "u"): ["p"], (f"{4:016x}", "u"): ["p"]}

    def browse(self, kind="all", **kwargs):
        kwargs.setdefault("changes", self.changes)
        return self.index.browse(kind, **kwargs)

    def hashes(self, result):
        return [entry.row.hash for entry in result.entries if entry.row]

    def test_empty_search_reaches_every_row(self):
        for kind, count in (("all", 30), ("models", 10), ("armour", 5)):
            result = self.browse(kind)
            self.assertEqual((len(result.entries), result.shown, result.total), (count, count, count))
            self.assertEqual(len({entry.row.hash for entry in result.entries}), count)

    def test_each_feature_alone(self):
        self.assertEqual(self.browse(filters={"type": {"texture"}}).shown, 10)
        self.assertEqual(self.browse(filters={"name": {search.NAMED}}).shown, 15)
        self.assertEqual(self.browse(filters={"name": {search.HASH_ONLY}}).shown, 15)
        self.assertEqual(self.browse(filters={"patched": {search.PATCHED}}).shown, 2)
        self.assertEqual(self.browse(filters={"patched": {search.STOCK}}).shown, 28)
        self.assertEqual(self.browse("armour", filters={"kit": {"Helmet"}}).shown, 2)

    def test_values_of_one_feature_make_a_union(self):
        both = self.browse(filters={"type": {"texture", "material"}})
        self.assertEqual(both.shown, 20)
        self.assertEqual(self.browse(filters={"type": set()}).shown, 30)

    def test_stacked_features_are_an_intersection(self):
        named = set(self.hashes(self.browse(filters={"name": {search.NAMED}})))
        units = set(self.hashes(self.browse(filters={"type": {"unit"}})))
        stacked = self.browse(filters={"name": {search.NAMED}, "type": {"unit"}})
        self.assertEqual(set(self.hashes(stacked)), named & units)
        self.assertEqual(stacked.shown, len(named & units))
        counted = sum(1 for i in range(30) if i % 3 == 0 and i % 2 == 0)
        self.assertEqual(stacked.shown, counted)
        three = self.browse(filters={"name": {search.NAMED}, "type": {"unit"}, "patched": {search.PATCHED}})
        patched = {f"{1:016x}", f"{4:016x}"}
        self.assertEqual(set(self.hashes(three)), named & units & patched)

    def test_search_text_and_filters_intersect(self):
        base = self.browse(query="name0", filters={"type": {"unit"}})
        self.assertTrue(all(row.kind == "unit" and "name0" in row.label.casefold()
                            for row in (entry.row for entry in base.entries)))
        self.assertEqual(base.shown, len(set(self.hashes(self.browse(query="name0"))) &
                                          set(self.hashes(self.browse(filters={"type": {"unit"}})))))
        self.assertEqual(self.browse(query="name0").total, 30)

    def test_clear_restores_the_unfiltered_count(self):
        self.assertEqual(self.browse(filters={}).shown, 30)
        self.assertEqual(self.browse(query="", filters={"type": set(), "name": set()}).shown, 30)

    def test_unknown_names_are_refused(self):
        with self.assertRaises(ValueError):
            self.browse("armour", filters={"type": {"unit"}})
        with self.assertRaises(ValueError):
            self.browse(group="kit")
        with self.assertRaises(ValueError):
            self.browse(sort="size")

    def test_groups_are_contiguous_and_counted(self):
        for kind, group in (("all", "type"), ("all", "name"), ("models", "name"),
                            ("armour", "kit")):
            for folded in ((), (next(iter(self.browse(kind, group=group).entries)).group,)):
                result = self.browse(kind, group=group, folded=folded)
                headers = [entry for entry in result.entries if entry.row is None]
                self.assertEqual(sum(entry.count for entry in headers), result.shown)
                position = 0
                for header in headers:
                    self.assertEqual(result.entries[position], header)
                    self.assertEqual(header.folded, header.group in folded)
                    rows = 0 if header.folded else header.count
                    body = result.entries[position + 1:position + 1 + rows]
                    self.assertEqual(len(body), rows)
                    self.assertTrue(all(entry.row is not None and entry.group == header.group
                                        for entry in body))
                    position += 1 + rows
                self.assertEqual(position, len(result.entries))

    def test_grouped_count_follows_filters(self):
        result = self.browse(group="type", filters={"name": {search.NAMED}})
        self.assertEqual({entry.group: entry.count for entry in result.entries if entry.row is None},
                         {"material": 5, "texture": 5, "unit": 5})

    def test_name_sort_puts_named_rows_first_and_reverses(self):
        result = self.browse()
        flags = [bool(entry.row.path) for entry in result.entries]
        self.assertEqual(flags, sorted(flags, reverse=True))
        named = [entry.row.label for entry in result.entries if entry.row.path]
        self.assertEqual(named, sorted(named, key=str.casefold))
        unnamed = [entry.row.hash for entry in result.entries if not entry.row.path]
        self.assertEqual(unnamed, sorted(unnamed))
        reverse = self.browse(reverse=True)
        self.assertEqual([entry.row for entry in reverse.entries], [entry.row for entry in result.entries][::-1])

    def test_reverse_is_exact_when_one_hash_has_two_types(self):
        twin = small_index()
        twin.rows["all"].append(search.Row(f"{1:016x}", "other", "", f"{1:016x}", ("0" * 16,)))
        forward = [entry.row for entry in twin.browse("all", sort="hash").entries]
        backward = [entry.row for entry in twin.browse("all", sort="hash", reverse=True).entries]
        self.assertEqual(backward, forward[::-1])

    def test_patched_needs_the_hash_and_the_type(self):
        wrong_type = {(f"{1:016x}", "t"): ["p"]}  # unit 1 is a "unit"; this patch is for a texture
        self.assertEqual(self.browse(changes=wrong_type, filters={"patched": {search.PATCHED}}).shown, 0)
        self.assertEqual(self.browse(filters={"patched": {search.PATCHED}}).shown, 2)

    def test_a_kit_named_like_a_number_is_not_named(self):
        shown = self.browse("armour", filters={"name": {search.NUMBER_ONLY}})
        self.assertEqual(shown.shown, 0)
        index = small_index([(5, "12345", "Armor"), (6, "Real", "Armor")])
        self.assertEqual([entry.row.kit["id"] for entry in index.browse("armour", filters={"name": {search.NUMBER_ONLY}}).entries], [5])

    def test_a_hex_stand_in_for_a_kit_name_counts_as_no_name(self):
        names = {"2eec8681": True, "117": True, "": True, "B-01 Tactical": False, "Cafe": False,
                 "9a7c0da": True, "123456789": True, "deadbeef1": False, "DEADBEEF": False}
        for name, number_only in names.items():
            with self.subTest(name=name):
                index = small_index([(5, name, "Armor")])
                (row,) = index.rows["armour"]
                self.assertEqual(index.named(row), not number_only)

    def test_offered_counts_follow_the_patches(self):
        before = dict(self.index.feature_values("all", "patched", {}))
        after = dict(self.index.feature_values("all", "patched", self.changes))
        self.assertEqual(before.get(search.PATCHED, 0), 0)
        self.assertEqual(after[search.PATCHED], 2)

    def test_a_group_without_rows_has_no_header(self):
        result = self.browse(filters={"type": {"unit"}}, group="type")
        self.assertEqual([entry.group for entry in result.entries if entry.row is None], ["unit"])

    def test_hash_and_type_sorts(self):
        by_hash = self.hashes(self.browse(sort="hash"))
        self.assertEqual(by_hash, sorted(by_hash))
        kinds = [entry.row.kind for entry in self.browse(sort="type").entries]
        self.assertEqual(kinds, sorted(kinds))

    def test_sort_applies_inside_each_group(self):
        result = self.browse(group="type", sort="hash", reverse=True)
        current = []
        for entry in result.entries:
            if entry.row is None:
                if current:
                    self.assertEqual(current, sorted(current, reverse=True))
                current = []
            else:
                current.append(entry.row.hash)
        self.assertEqual(current, sorted(current, reverse=True))

    def test_kit_number_matches_whole_or_start_only(self):
        def ids(query):
            return sorted(row.kit["id"] for row in self.index.query(query, "armour"))
        self.assertEqual(ids("117"), [117, 1170])
        self.assertEqual(ids("2117"), [2117])
        self.assertEqual(ids("3256958"), [3256958])
        self.assertEqual(ids("11"), [11, 117, 1170])
        self.assertEqual(ids("17"), [])
        self.assertEqual(ids("256958"), [])


if __name__ == "__main__":
    unittest.main()

