"""Unit tests for KNOWN_PEOPLE (the list of known people, the owner's decision of 2.12.2026). Run in the moderation image:
    docker run --rm --network none --entrypoint python -v "$PWD/moderation/app:/app:ro" -v "$PWD/moderation/tests:/t:ro" thechannel-moderation /t/test_known_people.py -v
Synthetic face prints (random unit vectors): no images needed. What must hold: only a NAMED man is shown, a named woman is always
blurred, and every doubt (two names, few or disagreeing sightings, a second face in the box, a female body) stays blurred."""
import sys
import unittest

import numpy as np

sys.path.insert(0, "/app")
import analyzer as A  # noqa: E402
import regional as R  # noqa: E402

LV = R.get_level("strict")
RNG = np.random.default_rng(7)


def unit(v):
    v = np.asarray(v, dtype=np.float32)
    return v / np.linalg.norm(v)


def person():
    return unit(RNG.normal(size=128))


def near(v, cos):
    """A print with exactly cosine `cos` to v (the same person seen again, or a look-alike)."""
    r = RNG.normal(size=128)
    r = r - (r @ v) * v
    r = unit(r)
    return unit(cos * v + np.sqrt(1 - cos * cos) * r)


def entry(pid, label, v):
    return {"id": pid, "name": pid, "label": label, "emb": [v.tolist()]}


def fig(prints=(), male=0.5, body=None, alone=True):
    f = R.Figure()
    for emb in prints:
        f.add_face(([0, 0, 90, 90], 1.0, male, False, emb), alone)
    if body is not None:
        f.add_body(400, body)
    return f


class KnownPeople(unittest.TestCase):
    def setUp(self):
        R.KNOWN_PEOPLE = True

    def tearDown(self):
        R.KNOWN_PEOPLE = False

    def test_flag_off_changes_nothing(self):
        R.KNOWN_PEOPLE = False
        f = fig([person()] * 3, male=0.97, body=0.8)
        self.assertEqual(f.decide(LV), "man")   # the gender models decide, exactly as before

    def test_a_man_by_the_models_only_stays_blurred(self):
        f = fig([person()] * 3, male=0.99, body=0.9)
        self.assertEqual(f.decide(LV), "likely_man")
        self.assertFalse(f.visible(LV, 1000))

    def test_a_named_man_is_shown(self):
        him = person()
        f = fig([near(him, 0.7)], male=0.3)        # even when the face model reads him as a woman
        men, women = R.match_known([f], [entry("rabbi", "man", him)], LV)
        self.assertEqual((men, women), (1, 0))
        self.assertEqual(f.decide(LV), "man")
        self.assertEqual(f.known["id"], "rabbi")

    def test_a_named_woman_is_always_blurred_even_if_she_also_fits_a_man(self):
        her, him = person(), person()
        p = near(her, 0.45)
        f = fig([p, p, p], male=0.99, body=0.9)
        known = [entry("her", "woman", her), entry("him", "man", unit(p))]   # p fits "him" perfectly
        R.match_known([f], known, LV)
        self.assertEqual(f.decide(LV), "known_woman")
        self.assertFalse(f.visible(LV, 1000))

    def test_below_the_threshold_nothing_is_shown(self):
        him = person()
        f = fig([near(him, R.KNOWN_MAN_MIN - 0.05)] * 3)
        R.match_known([f], [entry("him", "man", him)], LV)
        self.assertIsNone(f.known)
        self.assertNotEqual(f.decide(LV), "man")

    def test_two_names_that_compete_stay_blurred(self):
        a, b = person(), person()
        p = unit(near(a, 0.8) + near(b, 0.8))      # fits both men
        f = fig([p])
        R.match_known([f], [entry("a", "man", a), entry("b", "man", b)], LV)
        if f.known:                                  # only if one of them is the better match on EVERY matching print
            scores = {"a": float(p @ a), "b": float(p @ b)}
            self.assertEqual(f.known["id"], max(scores, key=scores.get))

    def test_another_man_matching_better_blocks_the_release(self):
        a, b = person(), person()
        good_a = near(a, 0.9)
        also_b = unit(0.7 * near(a, 0.6) + 0.7 * near(b, 0.95))
        f = fig([good_a, also_b])
        R.match_known([f], [entry("a", "man", a), entry("b", "man", b)], LV)
        self.assertIsNone(f.known)

    def test_disagreeing_sightings_stay_blurred(self):
        him = person()
        f = fig([near(him, 0.8), person(), person()])   # 1 of 3 prints is him (< KNOWN_AGREE)
        R.match_known([f], [entry("him", "man", him)], LV)
        self.assertIsNone(f.known)

    def test_a_video_needs_two_matching_sightings(self):
        him = person()
        one = fig([near(him, 0.8)])
        two = fig([near(him, 0.8), near(him, 0.75)])
        R.match_known([one, two], [entry("him", "man", him)], LV, min_sightings=2)
        self.assertIsNone(one.known)
        self.assertEqual(two.known["id"], "him")

    def test_a_female_body_blocks_a_named_man(self):
        him = person()
        f = fig([near(him, 0.9)], body=0.1)
        R.match_known([f], [entry("him", "man", him)], LV)
        self.assertIsNone(f.known)

    def test_a_face_shared_with_another_face_gives_no_print(self):
        him = person()
        f = fig([near(him, 0.95)], alone=False)
        self.assertEqual(f.prints, [])
        R.match_known([f], [entry("him", "man", him)], LV)
        self.assertIsNone(f.known)

    def test_the_moderators_correction_wins(self):
        him = person()
        f = fig([near(him, 0.9)])
        R.match_known([f], [entry("him", "man", him)], LV)
        f.override = "blur"
        self.assertEqual(f.decide(LV), "manual_blur")

    def test_bad_list_entries_are_ignored(self):
        bad = [{"id": "x", "label": "man", "emb": [[1, 2, 3]]}, {"id": "y", "label": "maybe", "emb": [person().tolist()]},
               {"id": "z", "label": "man", "emb": [[0] * 128]}]
        self.assertEqual(R._known_list(bad), [])

    def test_alone_faces(self):
        persons = [(np.array([0, 0, 100, 300]), 0.9), (np.array([200, 0, 300, 300]), 0.9)]
        faces = [(np.array([30, 10, 70, 50]), 0.9), (np.array([40, 60, 80, 100]), 0.9), (np.array([230, 10, 270, 50]), 0.9)]
        owners = [0, 0, 1]
        self.assertEqual(R.alone_faces(persons, faces, owners), [False, False, True])


class FakeAnalyzer:
    """detect_all() with fixed detections, to run plan_still() without models."""

    def __init__(self, persons, faces, bodies):
        self.t = A.Thresholds()
        self._out = (persons, [], faces, bodies)

    def detect_all(self, bgr, weak_min=None):
        return self._out


class PlanStill(unittest.TestCase):
    def setUp(self):
        R.KNOWN_PEOPLE = True

    def tearDown(self):
        R.KNOWN_PEOPLE = False

    def run_plan(self, known, male=0.99, body=0.9, extra_faces=()):
        him = known[0]["_v"] if known and "_v" in known[0] else None
        emb = near(him, 0.85) if him is not None else person()
        persons = [(np.array([100, 50, 300, 600], dtype=np.float32), 0.9)]
        faces = [(np.array([160, 70, 240, 150], dtype=np.float32), 0.9, male, False, emb)] + list(extra_faces)
        an = FakeAnalyzer(persons, faces, [body])
        bgr = np.zeros((800, 800, 3), dtype=np.uint8)
        return R.plan_still(an, bgr, LV, None, [{k: v for k, v in e.items() if k != "_v"} for e in known])

    def test_named_man_is_not_blurred(self):
        him = person()
        full, boxes, reasons, _, figs = self.run_plan([dict(entry("him", "man", him), _v=him)])
        self.assertEqual(boxes, [])
        self.assertEqual(figs[0].known["id"], "him")

    def test_unnamed_man_is_blurred(self):
        full, boxes, reasons, _, figs = self.run_plan([])
        self.assertEqual(len(boxes), 1)
        self.assertIn("likely_man", reasons)

    def test_a_face_without_a_body_is_blurred_even_if_male(self):
        lone = (np.array([500, 50, 580, 130], dtype=np.float32), 0.9, 0.99, False, person())
        him = person()
        full, boxes, reasons, _, figs = self.run_plan([dict(entry("him", "man", him), _v=him)], extra_faces=[lone])
        self.assertEqual(len(boxes), 1)   # the named man is shown, the bodiless face is blurred

    def test_summary_fields(self):
        him = person()
        _, _, _, _, figs = self.run_plan([dict(entry("him", "man", him), _v=him)])
        s = R.known_summary(figs)
        self.assertEqual((s["known_only"], s["known_men"], s["known_women"], s["unnamed"]), (True, 1, 0, 0))
        _, _, _, _, figs = self.run_plan([])    # the same man, not on the list: one figure could be named
        self.assertEqual(R.known_summary(figs)["unnamed"], 1)


if __name__ == "__main__":
    unittest.main()
