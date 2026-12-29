"""The reader that keeps the assistant's approved knowledge in step with the website's service list."""
import importlib.util
import json
import pathlib

SPEC = importlib.util.spec_from_file_location("sync", pathlib.Path(__file__).resolve().parents[1] / "scripts" / "sync_knowledge.py")
sync = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(sync)

ONE = {"slug": "web", "title": "Web", "summary": "A web service.", "items": ["Site", "Shop"], "tech": ["Go"]}


def ts(rows, header="export const services: Service[] = "):
    return "// comment\nexport type Service = { slug: string };\n\n" + header + json.dumps(rows, indent=2) + ";\n"


def test_reads_the_service_list_as_data():
    assert sync.parse_services(ts([ONE])) == [ONE]


def test_ignores_fields_the_assistant_does_not_use_and_their_order():
    richer = {"featured": True, "faqs": [{"question": "Q?", "answer": "A."}], "slug": "web", "problem": "P", "title": "Web", "category": "Build",
              "solution": "S", "summary": "A web service.", "tech": ["Go"], "items": ["Site", "Shop"]}
    assert sync.parse_services(ts([richer])) == [ONE]


def test_keeps_the_order_of_the_list():
    rows = [{**ONE, "slug": s} for s in ("b", "a", "c")]
    assert [r["slug"] for r in sync.parse_services(ts(rows))] == ["b", "a", "c"]


def test_text_with_quotes_brackets_and_unicode_survives():
    odd = {**ONE, "title": 'Say "hi" [now]', "summary": "Café: it's { fine }.", "items": ["a, b", "c ]"], "tech": ["C++"]}
    assert sync.parse_services(ts([odd])) == [odd]


def test_still_reads_the_older_hand_written_layout():
    old = '''export const services: Service[] = [
  { slug: "web", title: "Web", summary: "A web service.", items: ["Site", "Shop"], tech: ["Go"] },
  { slug: "ai", title: "AI", summary: "An AI service.", items: ["Bots"], tech: ["Python"] },
];'''
    assert [s["slug"] for s in sync.parse_services(old)] == ["web", "ai"]


def test_bad_input_gives_nothing_rather_than_a_wrong_answer():
    assert sync.parse_services("") == []
    assert sync.parse_services("export const services = [ not json at all ];") == []
    assert sync.parse_services(ts([{"slug": "web"}])) == []
    for missing in ("slug", "title", "summary", "items", "tech"):  # a row missing any one thing the assistant needs is not half used
        row = {k: v for k, v in ONE.items() if k != missing}
        assert sync.parse_services(ts([row])) == [], missing


def test_the_real_website_list_is_read_in_full():
    built = sync.build()
    assert len(built["services"]) == 12
    assert all(s["items"] and s["tech"] and s["title"] and s["summary"] for s in built["services"])
