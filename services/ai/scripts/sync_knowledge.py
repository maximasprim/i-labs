"""Regenerates app/knowledge_data.json from the website's own service and industry data,
so the assistant can only describe what the public site says. Run after editing apps/web/src/data/*.ts."""
import json
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parents[3]
WEB = ROOT / "apps" / "web" / "src" / "data"
OUT = pathlib.Path(__file__).resolve().parents[1] / "app" / "knowledge_data.json"

LIST = r"\[(.*?)\]"
STR = r'"((?:[^"\\]|\\.)*)"'


def strings(blob: str) -> list[str]:
    return [json.loads(f'"{s}"') for s in re.findall(STR, blob)]


def parse_services(text: str) -> list[dict]:
    """The service list is JSON inside a TypeScript declaration (`export const services: Service[] = [ ... ];`). Read it as data, so
    adding fields to a service, or reordering them, cannot break this. Only the fields the assistant uses are kept."""
    start = text.find("= [")
    if start != -1:
        try:
            rows = json.loads(text[start + 2:].rstrip().rstrip(";").rstrip())
            return [{"slug": r["slug"], "title": r["title"], "summary": r["summary"], "items": list(r["items"]), "tech": list(r["tech"])} for r in rows]
        except (ValueError, KeyError, TypeError):
            pass  # not in that form: fall back to the older hand-written layout below
    pat = re.compile(rf"slug:\s*{STR},\s*title:\s*{STR},\s*summary:\s*{STR},\s*items:\s*{LIST},\s*tech:\s*{LIST}", re.S)
    return [{"slug": m[0], "title": m[1], "summary": m[2], "items": strings(m[3]), "tech": strings(m[4])} for m in pat.findall(text)]


def parse_industries(text: str) -> list[dict]:
    pat = re.compile(rf"slug:\s*{STR},\s*name:\s*{STR},\s*note:\s*{STR},\s*needs:\s*{LIST},\s*services:\s*{LIST}", re.S)
    return [{"slug": m[0], "name": m[1], "note": m[2], "needs": strings(m[3]), "services": strings(m[4])} for m in pat.findall(text)]


def parse_builder(builder_ts: str, site_ts: str) -> dict:
    cats = []
    pat = re.compile(rf"id:\s*{STR},\s*label:\s*{STR},\s*description:\s*{STR},\s*suggestedService:\s*{STR},\s*features:\s*{LIST}", re.S)
    for m in pat.findall(builder_ts):
        cats.append({"id": m[0], "label": m[1], "service": m[3], "features": strings(m[4])})

    def arr(text: str, name: str) -> list[str]:
        found = re.search(rf"{name}\s*(?:=|:)\s*\[(.*?)\]", text, re.S)
        return strings(found.group(1)) if found else []

    return {
        "categories": cats,
        "platforms": arr(builder_ts, "builderPlatforms"),
        "integrations": arr(builder_ts, "builderIntegrations"),
        "timelines": arr(site_ts, "timelines"),
        "budgetRanges": arr(site_ts, "budgetRanges"),
    }


def build() -> dict:
    return {
        "services": parse_services((WEB / "services.ts").read_text()),
        "industries": parse_industries((WEB / "industries.ts").read_text()),
        "builder": parse_builder((WEB / "builder.ts").read_text(), (WEB.parent / "config" / "site.ts").read_text()),
    }


if __name__ == "__main__":
    data = build()
    if len(data["services"]) != 12 or len(data["industries"]) != 12:
        sys.exit(f"expected 12 services and 12 industries, found {len(data['services'])} and {len(data['industries'])}")
    b = data["builder"]
    if len(b["categories"]) != 8 or not (b["platforms"] and b["integrations"] and b["timelines"] and b["budgetRanges"]):
        sys.exit(f"builder options look incomplete: {len(b['categories'])} categories, {len(b['platforms'])} platforms")
    OUT.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n")
    print(f"wrote {OUT.relative_to(ROOT)}: {len(data['services'])} services, {len(data['industries'])} industries")
