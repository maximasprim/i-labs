#!/usr/bin/env python3
"""API contract test: proves docs/openapi.yaml describes the API that really runs.

It needs a running stack (database, Go API, AI service) with the e2e seed data. Run it with e2e/scripts/run-contract.sh,
which starts everything, runs this, and stops everything. It checks that:

  1. the spec is valid OpenAPI 3.1;
  2. the routes the API itself reports (`api -routes`) are exactly the routes in the spec;
  3. every operation is called for real, and every response status and body matches the spec (objects are closed, so a
     field added to the code but not to the spec fails here);
  4. for every admin operation, the roles in `x-roles` really are the only ones allowed: a signed-out caller gets 401,
     and a signed-in person with the wrong role, a deactivated account, or no staff profile at all gets 403;
  5. the rate limit answers 429 with Retry-After, in the documented shape.
"""
import struct, zlib, base64, hashlib, hmac, json, os, pathlib, re, subprocess, sys, time, urllib.error, urllib.request, uuid
import yaml
from jsonschema import Draft202012Validator
from openapi_spec_validator import validate as validate_spec

ROOT = pathlib.Path(__file__).resolve().parents[3]
BASE = os.environ.get("API_URL", "http://localhost:8080").rstrip("/")
SECRET = os.environ.get("JWT_SECRET", "e2e-local-secret-e2e-local-secret")
API_BIN = os.environ.get("API_BIN", "/tmp/primus-e2e/api")
DB_URL = os.environ.get("E2E_DB_URL", "postgres://postgres:pw@localhost:5432/primus_e2e?sslmode=disable")
UPLOAD_DIR = os.environ.get("E2E_UPLOAD_DIR", "/tmp/primus-e2e/uploads")
ZERO = "00000000-0000-0000-0000-000000000000"

spec = yaml.safe_load(pathlib.Path(os.environ.get("OPENAPI_SPEC", ROOT / "docs/openapi.yaml")).read_text())
fails: list[str] = []
covered: dict[tuple[str, str], set[int]] = {}

def fail(msg): fails.append(msg); print("  FAIL", msg)
def check(cond, msg):
    if not cond: fail(msg)
    return cond

# ---------- the spec's own operations, indexed ----------
ops: dict[tuple[str, str], dict] = {}
for tpl, item in spec["paths"].items():
    for m, op in item.items():
        if m in ("get", "post", "put", "patch", "delete"):
            ops[(m.upper(), tpl)] = op
patterns = [(re.compile("^" + re.sub(r"\{[^}]+\}", "[^/]+", t) + "$"), (m, t)) for (m, t) in ops]

def find_op(method, path):
    path = path.split("?")[0]
    # a literal path such as /admin/conversations/summary must win over /admin/conversations/{id}
    for (m, t) in ops:
        if m == method and t == path: return (m, t)
    for rx, key in patterns:
        if key[0] == method and rx.match(path): return key
    return None

def schema_errors(schema, instance):
    root = {"$ref": schema["$ref"], "components": spec["components"]} if "$ref" in schema else {**schema, "components": spec["components"]}
    v = Draft202012Validator(root, format_checker=Draft202012Validator.FORMAT_CHECKER)
    return sorted(f"{'/'.join(map(str, e.absolute_path)) or '(top)'}: {e.message[:140]}" for e in v.iter_errors(instance))[:4]

# ---------- http ----------
def make_png(w, h, text=None):
    """A small valid PNG, built by hand. `text` becomes a tEXt chunk, standing in for hidden data a camera or editor would add."""
    def chunk(t, d): return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d) & 0xffffffff)
    raw = b"".join(b"\x00" + b"".join(bytes((x * 9 % 256, y * 13 % 256, 120)) for x in range(w)) for y in range(h))
    out = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0))
    if text: out += chunk(b"tEXt", text)
    return out + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b"")

def multipart_body(parts):
    """parts: (field name, file name or None, bytes). Returns (content type, body)."""
    b = "----contract" + uuid.uuid4().hex
    out = b""
    for name, filename, data in parts:
        out += f'--{b}\r\nContent-Disposition: form-data; name="{name}"'.encode()
        out += (f'; filename="{filename}"\r\nContent-Type: application/octet-stream'.encode() if filename else b"") + b"\r\n\r\n" + data + b"\r\n"
    return f"multipart/form-data; boundary={b}", out + f"--{b}--\r\n".encode()

def http(method, path, body=None, token=None, headers=None, base=None, parts=None):
    if parts is not None:
        ctype_out, raw_body = multipart_body(parts)
        req = urllib.request.Request((base or BASE) + "/api/v1" + path, method=method, data=raw_body)
        req.add_header("Content-Type", ctype_out)
    else:
        req = urllib.request.Request((base or BASE) + "/api/v1" + path, method=method, data=None if body is None else json.dumps(body).encode())
        req.add_header("Content-Type", "application/json")
    if token: req.add_header("Authorization", "Bearer " + token)
    for k, v in (headers or {}).items(): req.add_header(k, v)
    try:
        r = urllib.request.urlopen(req, timeout=30); status, hdrs, raw = r.status, dict(r.headers), r.read().decode("utf-8", "surrogateescape")
    except urllib.error.HTTPError as e:
        status, hdrs, raw = e.code, dict(e.headers), e.read().decode("utf-8", "surrogateescape")
    ctype = hdrs.get("Content-Type", "")
    data = json.loads(raw) if "json" in ctype and raw else raw
    return status, hdrs, data

def call(method, path, body=None, who=None, expect=None, headers=None, parts=None):
    status, hdrs, data = http(method, path, body, TOKENS.get(who) if who else None, headers, parts=parts)
    key = find_op(method, path)
    if not check(key is not None, f"{method} {path}: not in the spec at all"): return status, data
    covered.setdefault(key, set()).add(status)
    responses = ops[key]["responses"]
    if check(str(status) in responses, f"{method} {key[1]} -> {status} is not a documented response (documented: {sorted(responses)}) body={str(data)[:120]}"):
        content = responses[str(status)].get("content", {})
        if "application/json" in content:
            check(isinstance(data, dict), f"{method} {key[1]} -> {status}: body is not JSON")
            if isinstance(data, dict):
                for e in schema_errors(content["application/json"]["schema"], data): fail(f"{method} {key[1]} -> {status}: {e}")
        if "text/csv" in content: check("csv" in hdrs.get("Content-Type", ""), f"{method} {key[1]}: expected text/csv")
    check("X-Request-Id" in hdrs or "X-Request-ID" in hdrs, f"{method} {path}: no X-Request-ID header")
    if expect is not None: check(status == expect, f"{method} {path}: expected {expect}, got {status} {str(data)[:140]}")
    return status, data

# ---------- tokens ----------
def b64(b): return base64.urlsafe_b64encode(b).rstrip(b"=")
def mint(sub):
    head = b64(json.dumps({"alg": "HS256", "typ": "JWT"}).encode())
    body = b64(json.dumps({"sub": sub, "aud": "authenticated", "exp": int(time.time()) + 3600}).encode())
    sig = b64(hmac.new(SECRET.encode(), head + b"." + body, hashlib.sha256).digest())
    return (head + b"." + body + b"." + sig).decode()

def sql(q):
    return subprocess.run(["psql", DB_URL, "-X", "-q", "-tA", "-c", q], capture_output=True, text=True, check=True).stdout.strip()

TOKENS: dict[str, str] = {}
def login(who):
    s, _, d = http("POST", "/dev/login", {"email": f"e2e-{who}@test.local"})
    assert s == 200, f"dev login for {who} failed: {s} {d}"
    return d["data"]["accessToken"]

def main():
    print("1. the spec itself")
    validate_spec(spec)
    check(spec["openapi"].startswith("3.1"), "spec should be OpenAPI 3.1")
    print("   valid OpenAPI", spec["openapi"], "with", len(ops), "operations")

    print("2. routes: the running API versus the spec")
    env = {**os.environ, "DATABASE_URL": DB_URL, "AI_SERVICE_URL": "http://127.0.0.1:8000", "AI_INTERNAL_TOKEN": "e2e-internal-token", "API_ENV": "development", "ADMIN_DEV_LOGIN": "true", "SUPABASE_JWT_SECRET": SECRET}
    out = subprocess.run([API_BIN, "-routes"], capture_output=True, text=True, env=env, timeout=30).stdout
    served = {tuple(l.split(" ", 1)) for l in out.splitlines() if re.match(r"^(GET|POST|PUT|PATCH|DELETE) /api/v1/", l)}
    served = {(m, p[len("/api/v1"):]) for m, p in served}
    dev_only = {("POST", "/dev/login"), ("POST", "/dev/portal-login"), ("POST", "/dev/portal-signup")}
    documented = set(ops)
    for r in sorted(served - dev_only - documented): fail(f"the API serves {r[0]} {r[1]} but the spec does not document it")
    for r in sorted(documented - served): fail(f"the spec documents {r[0]} {r[1]} but the API does not serve it")
    check(dev_only <= served, "the development login should exist in this stack")
    print(f"   {len(served)} routes served, {len(documented)} documented, {len(dev_only)} development-only")

    print("3. signing in")
    call("GET", "/health", None, None, 200)
    for who in ("owner", "admin", "sales", "editor", "pm"): TOKENS[who] = login(who)
    for who in ("ca", "cm", "cb", "cnew", "cout"): TOKENS[who] = mint(sql(f"select id from auth.users where email = 'e2e-{who}@test.local'"))
    # the development stand-in for a client signing in: any existing, not-deactivated account
    s_, _, d_ = http("POST", "/dev/portal-login", {"email": "e2e-cnew@test.local"}); check(s_ == 200 and d_["data"]["accessToken"], "dev portal login works")
    check(http("POST", "/dev/portal-login", {"email": "nobody@test.local"})[0] == 401, "dev portal login refuses unknown emails")
    check(http("POST", "/dev/portal-signup", {"email": "e2e-signup-check@test.local"})[2]["data"]["created"] is True, "dev portal signup creates a login")
    check(http("POST", "/dev/portal-signup", {"email": "e2e-signup-check@test.local"})[2]["data"]["created"] is False, "and is harmless to repeat")
    check(http("POST", "/dev/portal-signup", {"email": "not an email"})[0] == 400, "dev portal signup refuses a bad email")
    TOKENS["inactive"] = mint(sql("select id from auth.users where email = 'e2e-inactive@test.local'"))
    TOKENS["client"] = mint(sql("select id from auth.users where email = 'e2e-client@test.local'"))
    TOKENS["stranger"] = mint(str(uuid.uuid4()))
    owner_id = call("GET", "/admin/me", who="owner", expect=200)[1]["data"]["id"]

    tag = uuid.uuid4().hex[:8]
    print("4. staff content tools")
    art = {"slug": f"ct-{tag}", "title": "Contract test article", "excerpt": "An excerpt.", "bodyMd": "Body text that is long enough to publish. Portals need access control.", "categoryName": "Engineering", "tags": ["testing"], "status": "published", "publishAt": None, "canonicalUrl": "", "metaDescription": "", "readingMinutes": None}
    s, d = call("POST", "/admin/articles", art, "owner", 201); aid = d["data"]["id"] if s == 201 else ZERO
    call("POST", "/admin/articles", art, "owner", 409)
    call("POST", "/admin/articles", {}, "owner", 422)
    call("GET", f"/admin/articles/{aid}", None, "editor", 200)
    call("PUT", f"/admin/articles/{aid}", {**art, "title": "Contract test article (edited)"}, "editor", 200)
    call("PUT", f"/admin/articles/{aid}", {**art, "slug": "e2e-secure-client-portals"}, "owner", 409)
    call("GET", f"/admin/articles/{ZERO}", None, "owner", 404)
    call("GET", "/admin/articles?page=1&pageSize=5", None, "admin", 200)
    proj = {"slug": f"ct-p-{tag}", "name": "Contract test project", "designation": "demonstration", "industrySlug": "fintech", "solutionType": "web", "challenge": "A challenge.", "solution": "A solution.", "results": "", "externalUrl": "", "images": [{"url": "https://example.com/a.png", "alt": "A picture"}], "technologies": ["Go", "PostgreSQL"], "status": "published"}
    s, d = call("POST", "/admin/projects", proj, "owner", 201); pid = d["data"]["id"] if s == 201 else ZERO
    call("POST", "/admin/projects", proj, "owner", 409); call("POST", "/admin/projects", {}, "owner", 422)
    call("GET", f"/admin/projects/{pid}", None, "owner", 200); call("PUT", f"/admin/projects/{pid}", {**proj, "name": "Edited project"}, "owner", 200)
    call("PUT", f"/admin/projects/{ZERO}", proj, "owner", 404); call("GET", "/admin/projects", None, "owner", 200)
    prod = {"slug": f"ct-d-{tag}", "name": "Contract test product", "logoUrl": "", "category": "Tools", "industrySlug": "", "problem": "A problem.", "features": ["One"], "techStack": ["Go"], "images": [], "stage": "beta", "ownership": "owned", "websiteUrl": "", "demoUrl": "", "status": "published"}
    s, d = call("POST", "/admin/products", prod, "owner", 201); did = d["data"]["id"] if s == 201 else ZERO
    call("POST", "/admin/products", prod, "owner", 409); call("POST", "/admin/products", {}, "owner", 422)
    call("GET", f"/admin/products/{did}", None, "owner", 200); call("PUT", f"/admin/products/{did}", {**prod, "name": "Edited product"}, "owner", 200)
    call("PUT", f"/admin/products/{ZERO}", prod, "owner", 404); call("GET", "/admin/products", None, "owner", 200)

    print("4b. services, industries, questions and the technology catalogue")
    svc = {"slug": f"ct-s-{tag}", "title": "Contract test service", "summary": "A service made by the contract test.", "category": "Contract Cat", "problem": "A problem.", "solution": "A solution to it.",
           "deliverables": ["Deliverable one"], "technologies": ["Go"], "featured": False, "sortOrder": 900, "status": "draft"}
    s, d = call("POST", "/admin/services", svc, "editor", 201); sv_id = d["data"]["id"] if s == 201 else ZERO
    call("GET", f"/admin/services/{sv_id}", None, "editor", 200)
    call("POST", "/admin/services", svc, "editor", 409); call("POST", "/admin/services", {}, "editor", 422)
    call("POST", "/admin/services", {**svc, "slug": f"ct-s2-{tag}", "status": "published", "problem": ""}, "editor", 422)
    call("PUT", f"/admin/services/{sv_id}", {**svc, "status": "published", "featured": True}, "editor", 200)
    call("PUT", f"/admin/services/{ZERO}", svc, "editor", 404); call("GET", f"/admin/services/{ZERO}", None, "editor", 404)
    call("GET", "/admin/services?q=contract&status=published&page=1&pageSize=5", None, "editor", 200); call("GET", "/admin/services?status=bogus", None, "editor", 422)
    ind = {"slug": f"ct-i-{tag}", "name": "Contract test industry", "summary": "An industry made by the contract test.", "needs": ["A need"], "serviceSlugs": [svc["slug"], "web-development"], "sortOrder": 900, "status": "published"}
    s, d = call("POST", "/admin/industries", ind, "editor", 201); in_id = d["data"]["id"] if s == 201 else ZERO
    call("GET", f"/admin/industries/{in_id}", None, "editor", 200); call("POST", "/admin/industries", ind, "editor", 409)
    call("POST", "/admin/industries", {**ind, "slug": f"ct-i2-{tag}", "serviceSlugs": ["no-such-service"]}, "editor", 422)
    call("PUT", f"/admin/industries/{in_id}", {**ind, "summary": "An edited industry summary."}, "editor", 200); call("PUT", f"/admin/industries/{ZERO}", ind, "editor", 404)
    call("GET", "/admin/industries?q=contract", None, "editor", 200); call("GET", f"/admin/industries/{ZERO}", None, "editor", 404)
    faq = {"serviceSlug": svc["slug"], "question": f"Contract test question {tag}?", "answer": "A contract test answer.", "sortOrder": 900, "status": "published"}
    s, d = call("POST", "/admin/faqs", faq, "editor", 201); fq_id = d["data"]["id"] if s == 201 else ZERO
    call("POST", "/admin/faqs", {**faq, "serviceSlug": "", "question": f"Contract test general question {tag}?"}, "editor", 201)
    call("GET", f"/admin/faqs/{fq_id}", None, "editor", 200); call("POST", "/admin/faqs", {**faq, "serviceSlug": "no-such-service"}, "editor", 422)
    call("PUT", f"/admin/faqs/{fq_id}", {**faq, "answer": "An edited answer."}, "editor", 200); call("PUT", f"/admin/faqs/{ZERO}", faq, "editor", 404)
    call("GET", "/admin/faqs?q=contract", None, "editor", 200); call("GET", f"/admin/faqs/{ZERO}", None, "editor", 404)
    tech = {"name": f"CT Tech {tag}", "category": "Contract Group", "sortOrder": 900, "status": "published"}
    s, d = call("POST", "/admin/technologies", tech, "editor", 201); tc_id = d["data"]["id"] if s == 201 else ZERO
    call("GET", f"/admin/technologies/{tc_id}", None, "editor", 200); call("POST", "/admin/technologies", {**tech, "name": tech["name"].lower()}, "editor", 409)
    call("POST", "/admin/technologies", {"name": "!!!", "category": "x"}, "editor", 422)
    call("PUT", f"/admin/technologies/{tc_id}", {**tech, "sortOrder": 901}, "editor", 200); call("PUT", f"/admin/technologies/{ZERO}", tech, "editor", 404)
    call("GET", "/admin/technologies?q=ct", None, "editor", 200); call("GET", f"/admin/technologies/{ZERO}", None, "editor", 404)

    print("4c. what visitors see of it")
    s, d = call("GET", "/services", None, None, 200)
    slugs = [x["slug"] for x in d["data"]] if s == 200 else []
    check(svc["slug"] in slugs and "web-development" in slugs, "the new service and the starting ones should be listed")
    check(len(slugs) >= 12, f"the starting 12 services should still be there, saw {len(slugs)}")
    s, d = call("GET", f"/services/{svc['slug']}", None, None, 200)
    check(s == 200 and [f["question"] for f in d["data"]["faqs"]] == [faq["question"]], "the service shows its own published question")
    call("GET", "/services/no-such-service", None, None, 404); call("GET", "/services/Bad_Slug", None, None, 404)
    s, d = call("GET", "/industries", None, None, 200)
    mine = [x for x in d["data"] if x["slug"] == ind["slug"]] if s == 200 else []
    check(len(mine) == 1 and mine[0]["serviceSlugs"] == [svc["slug"], "web-development"], f"the industry lists its published services in order: {mine}")
    call("GET", f"/industries/{ind['slug']}", None, None, 200); call("GET", "/industries/no-such", None, None, 404)
    s, d = call("GET", "/faqs", None, None, 200)
    check(s == 200 and any(x["question"] == f"Contract test general question {tag}?" for x in d["data"]), "the general question should be listed")
    check(s == 200 and not any(x["question"] == faq["question"] for x in d["data"]), "a question about a service must not appear in the general list")
    s, d = call("GET", "/technologies", None, None, 200)
    check(s == 200 and any(g["category"] == "Contract Group" and f"CT Tech {tag}" in g["items"] for g in d["data"]), "the new technology should be in the catalogue")
    check(s == 200 and [g["category"] for g in d["data"]][:2] == ["Frontend", "Backend"], "the starting groups should come first, in order")
    # archiving hides everything again
    call("PUT", f"/admin/services/{sv_id}", {**svc, "status": "archived"}, "editor", 200)
    s, d = call("GET", "/services", None, None, 200)
    check(svc["slug"] not in [x["slug"] for x in d["data"]], "an archived service must disappear")
    call("GET", f"/services/{svc['slug']}", None, None, 404)
    s, d = call("GET", "/industries", None, None, 200)
    check([x for x in d["data"] if x["slug"] == ind["slug"]][0]["serviceSlugs"] == ["web-development"], "the industry stops listing a service that is archived")

    print("5. public catalogue")
    call("GET", "/articles", None, None, 200); call("GET", "/articles?q=portal&page=1&pageSize=3", None, None, 200)
    call("GET", "/articles?category=engineering&tag=testing", None, None, 200); call("GET", "/articles/facets", None, None, 200)
    s, d = call("GET", f"/articles/ct-{tag}", None, None, 200)
    check(s == 200 and d["data"]["article"]["title"].endswith("(edited)"), "the edited article should be what visitors see")
    call("GET", "/articles/no-such-article", None, None, 404)
    s, d = call("GET", "/projects?industry=fintech&type=web&tech=go", None, None, 200); call("GET", "/projects/facets", None, None, 200)
    call("GET", f"/projects/ct-p-{tag}", None, None, 200); call("GET", "/projects/no-such", None, None, 404)
    call("GET", "/products?category=tools&stage=beta&ownership=owned", None, None, 200); call("GET", "/products/facets", None, None, 200)
    call("GET", f"/products/ct-d-{tag}", None, None, 200); call("GET", "/products/no-such", None, None, 404)

    print("6. inquiries, briefs and the assistant")
    inq = {"fullName": "Contract Tester", "email": f"ct-{tag}@example.com", "organization": "Test Ltd", "country": "KE", "serviceSlug": "web-development", "description": "We need a patient portal with booking for our clinics.", "consent": True}
    call("POST", "/inquiries", inq, None, 201); call("POST", "/inquiries", {}, None, 422)
    call("POST", "/inquiries", {**inq, "email": "not-an-email"}, None, 422)
    call("POST", "/inquiries", {**inq, "email": f"bot-{tag}@example.com", "website": "http://spam.example"}, None, 201)
    brief = {"fullName": "Contract Tester", "email": f"ct-b-{tag}@example.com", "organization": "Test Ltd", "country": "KE", "consent": True, "category": "web-app", "features": ["Booking"], "platforms": ["web"], "integrations": [], "objectives": "A patient portal with online booking for our clinics.", "audience": "Patients", "timeline": "3-6 months", "budgetRange": "", "extra": "", "requestConsultation": False, "requirementsMd": "# Requirements\n\n- Booking"}
    call("POST", "/briefs", brief, None, 201); call("POST", "/briefs", {}, None, 422)
    call("GET", "/assistant/status", None, None, 200)
    s, d = call("POST", "/assistant/chat", {"message": "We need a secure client portal for our clinic"}, None, 200)
    sid = d["data"]["sessionId"] if s == 200 else ""
    check(s == 200 and d["data"]["mode"] in ("ai", "fallback"), "a normal question should be answered")
    call("POST", "/assistant/chat", {"message": "More detail please", "sessionId": sid}, None, 200)
    s, d = call("POST", "/assistant/chat", {"message": "How much does it cost?", "sessionId": sid}, None, 200)
    check(s == 200 and d["data"]["escalate"] is True and d["data"]["mode"] == "escalated", "a pricing question must be handed to a person")
    call("POST", "/assistant/chat", {}, None, 422); call("POST", "/assistant/chat", {"message": "x" * 1001}, None, 422)
    s, _ = call("POST", "/assistant/brief", {"sessionId": sid}); check(s in (200, 422), f"assistant brief for a short chat: unexpected {s}")
    call("POST", "/assistant/brief", {"sessionId": "does-not-exist-0000000000000000"}, None, 404); call("POST", "/assistant/brief", {}, None, 422)


    print("6b. file attachments")
    PDF = b"%PDF-1.4\n"  # a real one-page file, with the index PDF readers look for
    offsets = []
    for n, obj in enumerate([b"<</Type/Catalog/Pages 2 0 R>>", b"<</Type/Pages/Kids[3 0 R]/Count 1>>", b"<</Type/Page/Parent 2 0 R/MediaBox[0 0 10 10]>>"], 1):
        offsets.append(len(PDF))
        PDF += b"%d 0 obj\n%s\nendobj\n" % (n, obj)
    start = len(PDF)
    PDF += b"xref\n0 4\n0000000000 65535 f \n" + b"".join(b"%010d 00000 n \n" % o for o in offsets)
    PDF += b"trailer\n<</Size 4/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n" % start
    s, d = call("GET", "/uploads/config", None, None, 200)
    check(s == 200 and d["data"].get("enabled") is True and d["data"]["maxFiles"] == 3 and ".pdf" in d["data"]["accept"], f"uploads should be on in this stack: {d}")
    s, d = call("POST", "/uploads", None, None, 201, parts=[("file", "contract brief.pdf", PDF)])
    up = d["data"]["id"] if s == 201 else ZERO
    check(s == 201 and d["data"]["kind"] == "pdf" and d["data"]["name"] == "contract brief.pdf" and d["data"]["size"] == len(PDF), f"upload reply: {d}")
    call("POST", "/uploads", None, None, 422, parts=[("file", "invoice.pdf", b"MZ\x90\x00 a program, not a pdf")])
    call("POST", "/uploads", None, None, 400, parts=[("upload", "a.pdf", PDF)])
    call("POST", "/uploads", None, None, 400, parts=[("file", "a.pdf", PDF), ("file", "b.pdf", PDF)])
    call("POST", "/uploads", {}, None, 400)  # JSON instead of a file
    call("POST", "/uploads", None, None, 413, parts=[("file", "big.pdf", b"%PDF-1.4\n" + b"x" * (4 * 1024 * 1024 + 10))])
    # An inquiry carries the file; unknown or reused files are field errors and save nothing.
    inq2 = {**inq, "email": f"ct-a-{tag}@example.com", "attachmentIds": [up]}
    call("POST", "/inquiries", {**inq2, "attachmentIds": [ZERO]}, None, 422)
    call("POST", "/inquiries", {**inq2, "attachmentIds": ["not-an-id"]}, None, 422)
    call("POST", "/inquiries", {**inq2, "attachmentIds": [up, up]}, None, 422)
    s, d = call("POST", "/inquiries", {**inq2, "attachmentIds": [up] * 1 + [str(uuid.uuid4())] }, None, 422)
    check(s == 422 and "attachmentIds" in d["error"]["fields"], f"an unknown attachment should be a field error: {d}")
    check(sql(f"select count(*) from project_inquiries where email = 'ct-a-{tag}@example.com'") == "0", "a refused inquiry must not be saved")
    call("POST", "/inquiries", inq2, None, 201)
    call("POST", "/inquiries", {**inq2, "email": f"ct-b2-{tag}@example.com"}, None, 422)  # the file is already attached to the first inquiry
    s, d = call("GET", "/admin/leads?q=" + inq2["email"], None, "sales", 200)
    lead2 = d["data"][0]["id"] if s == 200 and d["data"] else ZERO
    s, d = call("GET", f"/admin/leads/{lead2}", None, "sales", 200)
    files = d["data"]["attachments"] if s == 200 else []
    check(len(files) == 1 and files[0]["id"] == up and files[0]["name"] == "contract brief.pdf", f"the lead should list its file: {files}")
    call("GET", f"/admin/uploads/{up}/download", None, "sales", 200)
    st, hd, raw = http("GET", f"/admin/uploads/{up}/download", None, TOKENS["sales"])
    check(st == 200 and raw == PDF.decode(), "the download should be the exact file that was uploaded")
    check(hd.get("Content-Disposition", "").startswith("attachment") and hd.get("X-Content-Type-Options") == "nosniff" and "sandbox" in hd.get("Content-Security-Policy", ""), f"a download must be an attachment that cannot run: {hd}")
    check(sql(f"select count(*) from audit_logs where action = 'attachment.downloaded' and entity_id = '{lead2}'") == "2", "each download should be audited")
    # Files nobody has attached are not reachable by staff, and the erase is limited to owners and admins.
    s, d = call("POST", "/uploads", None, None, 201, parts=[("file", "unsent.pdf", PDF)])
    call("GET", f"/admin/uploads/{d['data']['id']}/download", None, "owner", 404)
    call("POST", f"/admin/uploads/{d['data']['id']}/erase", None, "owner", 404)
    call("POST", f"/admin/uploads/{up}/text", {}, "owner", None)
    call("POST", f"/admin/uploads/{up}/erase", None, "sales", 403)
    up_key = sql(f"select storage_key from inquiry_attachments where id = '{up}'")
    check(bool(list(pathlib.Path(UPLOAD_DIR).rglob(up_key))), "before the erase the stored file should be on disk")
    call("POST", f"/admin/uploads/{up}/erase", {}, "admin", 200)
    call("POST", f"/admin/uploads/{up}/erase", {}, "admin", 404)
    call("GET", f"/admin/uploads/{up}/download", None, "owner", 404)
    call("GET", f"/admin/uploads/{ZERO}/download", None, "owner", 404)
    check(not list(pathlib.Path(UPLOAD_DIR).rglob(up_key)), "after an erase the stored file must be gone from disk, not just from the database")
    check(sql(f"select count(*) from storage_orphans where storage_key = '{up_key}'") == "0", "and it must no longer be queued for removal")

    print("6c. picture library")
    PNG = make_png(16, 12, b"Comment\x00GPSLatitude=-4.0435 secret-owner")
    s, d = call("GET", "/admin/media", None, "editor", 200)
    check(isinstance(d["meta"]["total"], int), "the library lists with paging")
    call("GET", "/admin/media", None, "sales", 403); call("GET", "/admin/media", None, None, 401)
    s, d = call("POST", "/admin/media", None, "editor", 201, parts=[("alt", None, b"A contract test picture"), ("file", "zz contract.png", PNG)])
    pic = d["data"]["id"] if s == 201 else ZERO
    check(s == 201 and d["data"]["url"] == f"/media/{pic}" and d["data"]["width"] == 16 and d["data"]["height"] == 12 and d["data"]["kind"] == "png", f"added picture: {d}")
    call("POST", "/admin/media", None, "editor", 422, parts=[("file", "a.png", PNG)])  # no description
    call("POST", "/admin/media", None, "editor", 422, parts=[("alt", None, b"ab"), ("file", "a.png", PNG)])
    call("POST", "/admin/media", None, "editor", 422, parts=[("alt", None, b"A description"), ("file", "a.pdf", b"%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n")])
    call("POST", "/admin/media", None, "editor", 413, parts=[("alt", None, b"A description"), ("file", "big.png", b"\x89PNG\r\n\x1a\n" + b"x" * (4 * 1024 * 1024 + 10))])
    call("POST", "/admin/media", None, "sales", 403, parts=[("alt", None, b"A description"), ("file", "a.png", PNG)])
    call("POST", "/admin/media", None, None, 401, parts=[("alt", None, b"A description"), ("file", "a.png", PNG)])
    call("POST", "/admin/media", {}, "editor", 400)  # JSON instead of a form
    # the public sees a clean copy, cached for a year
    call("GET", f"/media/{pic}", None, None, 200)
    st, hd, body = http("GET", f"/media/{pic}")
    raw_bytes = body.encode("utf-8", "surrogateescape")
    check(raw_bytes.startswith(b"\x89PNG") and b"secret-owner" not in raw_bytes and b"GPSLatitude" not in raw_bytes and b"tEXt" not in raw_bytes, "the published picture must be a valid PNG without the hidden text")
    hl = {k.lower(): v for k, v in hd.items()}  # header names are case-insensitive
    check(hl.get("content-type") == "image/png" and "immutable" in hl.get("cache-control", "") and hl.get("x-content-type-options") == "nosniff" and hl.get("etag", "").startswith('"'), f"picture headers: {hd}")
    call("GET", f"/media/{pic}", None, None, 304, headers={"If-None-Match": hl["etag"]})
    call("GET", f"/media/{ZERO}", None, None, 404); call("GET", "/media/not-an-id", None, None, 404)
    # description
    s, d = call("PATCH", f"/admin/media/{pic}", {"alt": "A better description"}, "editor", 200)
    check(d["data"]["alt"] == "A better description", "the description changed")
    call("PATCH", f"/admin/media/{pic}", {"alt": "x"}, "editor", 422)
    call("PATCH", f"/admin/media/{ZERO}", {"alt": "A description"}, "editor", 404)
    call("PATCH", f"/admin/media/{pic}", {"alt": "A description"}, "sales", 403)
    # a picture that a page shows cannot be erased from under it
    sql(f"insert into articles (slug, title, body_md, status) values ('ct-media-{tag}', 'CT Article', 'See ![x](/media/{pic})', 'draft')")
    s, d = call("POST", f"/admin/media/{pic}/erase", {}, "editor", 409)
    check("CT Article" in d["error"]["message"] and d["error"]["code"] == "media_in_use", f"the page should be named: {d}")
    call("POST", f"/admin/media/{pic}/erase", {}, "sales", 403)
    pic_key = sql(f"select storage_path from media where id = '{pic}'")
    check(bool(list(pathlib.Path(UPLOAD_DIR).rglob(pic_key))), "the stored picture should be on disk")
    sql(f"update articles set body_md = 'No picture' where slug = 'ct-media-{tag}'")
    call("POST", f"/admin/media/{pic}/erase", {}, "editor", 200)
    call("POST", f"/admin/media/{pic}/erase", {}, "editor", 404)
    call("GET", f"/media/{pic}", None, None, 404)
    check(not list(pathlib.Path(UPLOAD_DIR).rglob(pic_key)), "an erased picture's file must be gone from disk")
    check(sql(f"select count(*) from audit_logs where entity = 'media' and entity_id = '{pic}'") == "3", "adding, describing and erasing a picture are each audited once, and refused attempts are not")

    print("7. consultations")
    s, d = call("GET", "/consultations/config", None, None, 200); check(d["data"]["enabled"] is False, "booking should start closed")
    call("GET", "/consultations/slots", None, None, 200)
    book = {"fullName": "Contract Tester", "email": f"ct-c-{tag}@example.com", "topic": "A portal", "startsAt": "2030-01-01T09:00:00Z", "timezone": "Africa/Nairobi", "consent": True}
    call("POST", "/consultations", book, None, 503)
    s, cur = call("GET", "/admin/consultations/availability", None, "owner", 200)
    cfg = {**cur["data"]["config"], "enabled": True, "weekly": {k: [{"start": "00:00", "end": "23:30"}] for k in ("mon", "tue", "wed", "thu", "fri", "sat", "sun")}, "minNoticeHours": 1, "maxDaysAhead": 30, "maxPerDay": 20}
    call("PUT", "/admin/consultations/availability", cfg, "owner", 200); call("PUT", "/admin/consultations/availability", {}, "owner", 422)
    call("GET", "/consultations/config", None, None, 200)
    s, d = call("GET", "/consultations/slots?from=" + time.strftime("%Y-%m-%d", time.gmtime(time.time() + 2 * 86400)), None, None, 200)
    slots = d["data"]["slots"] if s == 200 else []
    if check(len(slots) >= 2, "with booking open there should be free times"):
        call("POST", "/consultations", {**book, "startsAt": slots[0]}, None, 201)
        call("POST", "/consultations", {**book, "email": f"ct-d-{tag}@example.com", "startsAt": slots[0]}, None, 409)
    call("POST", "/consultations", {}, None, 422)
    call("GET", "/consultations/slots?from=not-a-date", None, None, 422)
    s, d = call("GET", "/admin/consultations?upcoming=true", None, "sales", 200)
    cid = d["data"][0]["id"] if s == 200 and d["data"] else ZERO
    call("GET", "/admin/consultations?status=requested&page=1&pageSize=5", None, "owner", 200); call("GET", "/admin/consultations?status=bogus", None, "owner", 422)
    call("PATCH", f"/admin/consultations/{cid}", {"status": "confirmed", "meetingUrl": "not a web address"}, "sales", 422)
    call("PATCH", f"/admin/consultations/{cid}", {"status": "bogus"}, "sales", 422)
    s, d = call("PATCH", f"/admin/consultations/{cid}", {"status": "confirmed", "meetingUrl": "https://meet.example.com/abc"}, "sales", 200)
    check(s == 200 and d["data"]["status"] == "confirmed" and d["data"]["meetingUrl"] == "https://meet.example.com/abc", "the confirmed request should carry its meeting link")
    call("PATCH", f"/admin/consultations/{cid}", {"status": "confirmed"}, "sales", 409)  # already confirmed
    call("PATCH", f"/admin/consultations/{ZERO}", {"status": "cancelled"}, "sales", 404)

    print("8. leads and lead intelligence")
    s, d = call("GET", "/admin/leads?q=" + inq["email"], None, "sales", 200)
    lid = d["data"][0]["id"] if s == 200 and d["data"] else ZERO
    check(lid != ZERO, "the inquiry sent a moment ago should be a lead")
    for q in ("status=new", "service=web-development", "assigned=unassigned", "assigned=me", "priority=high", "priority=low", "overdue=true",
              "from=2020-01-01&to=2099-12-31", "sort=priority", "page=1&pageSize=2"):
        call("GET", "/admin/leads?" + q, None, "owner", 200)
    for q in ("status=bogus", "priority=urgent", "from=nope"): call("GET", "/admin/leads?" + q, None, "owner", 422)
    call("GET", f"/admin/leads/{lid}", None, "sales", 200); call("GET", f"/admin/leads/{ZERO}", None, "sales", 404)
    me_sales = call("GET", "/admin/me", who="sales", expect=200)[1]["data"]["id"]
    call("PATCH", f"/admin/leads/{lid}", {"status": "contacted"}, "sales", 200)
    call("PATCH", f"/admin/leads/{lid}", {"assignedTo": me_sales, "followUpAt": "2030-02-01T09:00:00Z"}, "sales", 200)
    call("PATCH", f"/admin/leads/{lid}", {"assignedTo": owner_id}, "sales", 403)
    call("PATCH", f"/admin/leads/{lid}", {"status": "bogus"}, "owner", 422); call("PATCH", f"/admin/leads/{ZERO}", {"status": "won"}, "owner", 404)
    call("POST", f"/admin/leads/{lid}/notes", {"body": "Called the client."}, "sales", 201); call("POST", f"/admin/leads/{lid}/notes", {}, "sales", 422)
    call("POST", f"/admin/leads/{ZERO}/notes", {"body": "x"}, "sales", 404)
    call("PUT", f"/admin/leads/{lid}/priority", {"band": "high", "reason": "Strong fit"}, "sales", 200)
    call("PUT", f"/admin/leads/{lid}/priority", {"band": None}, "sales", 200); call("PUT", f"/admin/leads/{lid}/priority", {"band": "high"}, "sales", 422)
    call("PUT", f"/admin/leads/{ZERO}/priority", {"band": "low", "reason": "Not a real lead"}, "sales", 404)
    call("DELETE", f"/admin/leads/{ZERO}", None, "owner", 404)
    call("POST", f"/admin/leads/{lid}/insights", {}, "sales", 200); call("POST", f"/admin/leads/{ZERO}/insights", {}, "sales", 404)
    call("GET", "/admin/reports", None, "sales", 200); call("GET", "/admin/reports?from=2026-01-01&to=2026-06-30", None, "owner", 200); call("GET", "/admin/reports?from=2020-01-01&to=2099-12-31", None, "owner", 422)
    s, d = call("GET", "/admin/scoring", None, "admin", 200)
    call("PUT", "/admin/scoring", d["data"]["config"], "admin", 200); call("PUT", "/admin/scoring", {}, "admin", 422)
    call("GET", "/admin/staff", None, "sales", 200)
    ed = call("GET", "/admin/dashboard", None, "editor", 200)[1]["data"]; sa = call("GET", "/admin/dashboard", None, "sales", 200)[1]["data"]; ow = call("GET", "/admin/dashboard", None, "owner", 200)[1]["data"]
    check(set(ed) == {"published"}, f"editors should see only publication counts, saw {sorted(ed)}")
    check("leadsByStatus" in sa and "recentActivity" not in sa, f"sales should see lead numbers but not the audit log, saw {sorted(sa)}")
    check("leadsByStatus" in ow and "recentActivity" in ow, f"owners should see everything, saw {sorted(ow)}")
    s, _, csv = http("GET", "/admin/leads/export.csv", None, TOKENS["owner"]); call("GET", "/admin/leads/export.csv", None, "owner", 200)
    check("Reference" in csv or "reference" in csv.lower(), "the export should be a CSV with a header row")

    print("9. assistant settings and saved conversations")
    s, d = call("GET", "/admin/assistant", None, "owner", 200)
    check(s == 200 and d["data"].get("enabled") is True and "status" in d["data"], f"the assistant status should include provider details: {str(d)[:160]}")
    s, d = call("POST", "/admin/assistant/provider", {"provider": "openai"}, "owner", 200)
    check(s == 200 and d["data"]["status"]["chain"][0] == "openai", "openai should now be tried first")
    call("POST", "/admin/assistant/provider", {"provider": "gemini"}, "owner", 409)  # no key for it in this stack
    call("POST", "/admin/assistant/provider", {"provider": "bogus"}, "owner", 422)
    s, d = call("GET", "/admin/conversations/summary", None, "sales", 200); check(d["data"]["saving"] is True, "saving should be on in this stack")
    s, d = call("GET", "/admin/conversations", None, "sales", 200); check(len(d["data"]) >= 1, "the chat above should have been saved")
    call("GET", "/admin/conversations?escalated=true&q=portal", None, "owner", 200); call("GET", "/admin/conversations?escalated=false", None, "owner", 422)
    call("GET", "/admin/conversations?q=" + "a" * 101, None, "owner", 422)
    cvid = d["data"][0]["id"] if d["data"] else ZERO
    call("GET", f"/admin/conversations/{cvid}", None, "sales", 200); call("GET", f"/admin/conversations/{ZERO}", None, "sales", 404)
    call("POST", f"/admin/conversations/{cvid}/erase", None, "admin", 200); call("POST", f"/admin/conversations/{cvid}/erase", None, "admin", 404)

    print("10. team")
    call("GET", "/admin/team", None, "admin", 200)
    s, d = call("POST", "/admin/team", {"email": "e2e-newhire@test.local", "fullName": "New Hire", "role": "editor"}, "admin", 201)
    nid = d["data"]["id"] if s == 201 else ZERO
    call("POST", "/admin/team", {"email": "e2e-newhire@test.local", "fullName": "New Hire", "role": "editor"}, "admin", 409)
    call("POST", "/admin/team", {"email": "e2e-client@test.local", "fullName": "Boss", "role": "owner"}, "admin", 403)
    call("POST", "/admin/team", {"email": "nobody-at-all@test.local", "fullName": "Nobody", "role": "sales"}, "owner", 422); call("POST", "/admin/team", {}, "owner", 422)
    call("PATCH", f"/admin/team/{nid}", {"role": "sales", "fullName": "New Hire Renamed"}, "admin", 200); call("PATCH", f"/admin/team/{nid}", {"isActive": False}, "admin", 200)
    call("PATCH", f"/admin/team/{owner_id}", {"isActive": False}, "owner", 409); call("PATCH", f"/admin/team/{ZERO}", {"isActive": False}, "owner", 404)
    call("PATCH", f"/admin/team/{nid}", {"role": "bogus"}, "owner", 422)

    print("10b. company details and notification recipients")
    call("GET", "/site/company", None, None, 200)
    call("GET", "/admin/settings/company", None, "admin", 200)
    call("PUT", "/admin/settings/company", {"email": "hello@example.com", "phone": "+254 700 000000", "address": "1 Example Road", "social": {"linkedin": "https://www.linkedin.com/company/example", "github": "", "x": ""}}, "admin", 200)
    s, d = call("GET", "/site/company", None, None, 200); check(d["data"]["email"] == "hello@example.com", "the public endpoint must show what staff saved")
    call("PUT", "/admin/settings/company", {"email": "nope", "phone": "", "address": "", "social": {"linkedin": "javascript:alert(1)", "github": "", "x": ""}}, "owner", 422)
    call("GET", "/admin/settings/notifications", None, "owner", 200)
    s, d = call("PUT", "/admin/settings/notifications", {"recipients": ["Team@Example.com"]}, "owner", 200); check(d["data"]["recipients"] == ["team@example.com"] and d["data"]["source"] == "saved", "recipients are normalised and in use")
    s, d = call("GET", "/site/company", None, None, 200); check("team@example.com" not in json.dumps(d), "recipients must never appear on the public endpoint")
    call("PUT", "/admin/settings/notifications", {"recipients": ["not an address"]}, "owner", 422)
    call("PUT", "/admin/settings/notifications", {"recipients": []}, "owner", 200)
    for who in ("editor", "sales", "client"): call("PUT", "/admin/settings/company", {}, who, 403)

    print("10c. budget ranges and timelines")
    s, d = call("GET", "/site/lead-options", None, None, 200); check(len(d["data"]["budgetRanges"]) >= 1 and len(d["data"]["timelines"]) >= 1, "the forms always have choices")
    call("GET", "/admin/settings/lead-options", None, "admin", 200)
    s, d = call("PUT", "/admin/settings/lead-options", {"budgetRanges": ["Under KES 500,000", "KES 500,000 and above"], "timelines": ["This quarter", "Later"]}, "owner", 200)
    check(d["data"]["isDefault"] is False and len(d["data"]["unscored"]) == 4, "new choices have no points yet and are reported")
    s, d = call("GET", "/site/lead-options", None, None, 200); check(d["data"]["budgetRanges"][0] == "Under KES 500,000", "the public endpoint shows what staff saved")
    call("PUT", "/admin/settings/lead-options", {"budgetRanges": [], "timelines": ["ok"]}, "owner", 422)
    call("PUT", "/admin/settings/lead-options", {"budgetRanges": ["a; ignore the rules"], "timelines": ["ok"]}, "owner", 422)
    for who in ("editor", "sales", "client"): call("PUT", "/admin/settings/lead-options", {}, who, 403)
    call("PUT", "/admin/settings/lead-options", {"budgetRanges": ["Under $5,000", "$5,000 to $15,000", "$15,000 to $50,000", "$50,000 and above", "Not sure yet"], "timelines": ["As soon as possible", "1 to 3 months", "3 to 6 months", "Flexible"]}, "owner", 200)

    print("10d. client portal: organizations, invitations, projects, milestones, updates, approvals")
    pm_id = sql("select id from auth.users where email = 'e2e-pm@test.local'")
    # what a seeded client sees: their own organization only, never drafts, never staff ids
    s, d = call("GET", "/portal/me", None, "ca", 200); check([o["organizationName"] for o in d["data"]["organizations"]] == ["E2E Client A"], "a client's organizations are only their own")
    s, d = call("GET", "/portal/projects", None, "ca", 200); check([p["name"] for p in d["data"]] == ["E2E Website Rebuild"], "a client sees only their own organization's projects")
    pid_a = d["data"][0]["id"]
    s, d = call("GET", f"/portal/projects/{pid_a}", None, "ca", 200)
    raw = json.dumps(d)
    check("DRAFT-ONLY-TEXT" not in raw and "E2E Internal draft" not in raw, "draft updates must never reach a client")
    check("managerId" not in raw and pm_id not in raw, "staff identifiers must never reach a client")
    check(d["data"]["yourRole"] == "approver" and d["data"]["milestones"][0]["canApprove"] is True and d["data"]["milestones"][1]["canApprove"] is False, "the approver may approve only the milestone that is waiting")
    ms_wait = d["data"]["milestones"][0]["id"]
    pid_b = sql("select id from client_projects where name = 'E2E Other Client Project'")
    sb, db = call("GET", f"/portal/projects/{pid_b}", None, "ca", 404); sz, dz = call("GET", f"/portal/projects/{ZERO}", None, "ca", 404)
    check(db == dz, "another organization's project must look exactly like a missing one")
    call("GET", "/portal/projects/not-an-id", None, "ca", 404)
    call("POST", f"/portal/milestones/{ms_wait}/approve", {}, "cm", 403)
    ms_b = sql("select id from project_milestones where title = 'E2E Other sign-off'")
    call("POST", f"/portal/milestones/{ms_b}/approve", {}, "ca", 404)
    call("GET", "/portal/me", None, "cout", 403); call("GET", "/portal/me", None, "owner", 403); call("GET", "/portal/me", None, None, 401)

    # staff build an organization
    s, d = call("POST", "/admin/portal/organizations", {"name": f"Contract Org {tag}"}, "pm", 201); org = d["data"]["id"]
    call("POST", "/admin/portal/organizations", {"name": " "}, "pm", 422)
    s, d = call("GET", "/admin/portal/managers", None, "pm", 200); check(any(x["id"] == pm_id and x["role"] == "project_manager" for x in d["data"]) and not any(x["role"] in ("editor", "sales") for x in d["data"]), "project manager candidates are owners, admins and project managers only")
    call("GET", "/admin/portal/organizations", None, "pm", 200)
    s, d = call("GET", f"/admin/portal/organizations?q=Contract+Org+{tag}&status=active", None, "pm", 200); check(len(d["data"]) == 1 and d["meta"]["total"] == 1, "organization search and filter")
    call("GET", f"/admin/portal/organizations/{org}", None, "pm", 200); call("GET", f"/admin/portal/organizations/{ZERO}", None, "pm", 404)
    call("PATCH", f"/admin/portal/organizations/{org}", {"name": f"Contract Org {tag} renamed"}, "admin", 200)
    call("PATCH", f"/admin/portal/organizations/{org}", {}, "admin", 422)
    # invitations: only a hash is stored, the link is shown once, and it only works for the invited, confirmed account
    s, d = call("POST", f"/admin/portal/organizations/{org}/invitations", {"email": "e2e-cnew@test.local", "role": "approver"}, "pm", 201)
    token = d["data"]["acceptUrl"].split("token=")[1]
    check(sql(f"select count(*) from client_invitations where token_hash = '{token}'") == "0", "the invitation secret must not be stored")
    check(token not in json.dumps(call("GET", f"/admin/portal/organizations/{org}", None, "pm", 200)[1]), "the organization view must never contain an invitation secret")
    call("POST", f"/admin/portal/organizations/{org}/invitations", {"email": "e2e-cnew@test.local", "role": "member"}, "pm", 409)
    call("POST", f"/admin/portal/organizations/{org}/invitations", {"email": "nope", "role": "member"}, "pm", 422)
    call("POST", f"/admin/portal/organizations/{ZERO}/invitations", {"email": "x@y.co", "role": "member"}, "pm", 404)
    s, d2 = call("POST", f"/admin/portal/organizations/{org}/invitations", {"email": "e2e-cout@test.local", "role": "member"}, "pm", 201)
    inv2 = d2["data"]["invitation"]["id"]
    call("DELETE", f"/admin/portal/invitations/{inv2}", None, "pm", 204); call("DELETE", f"/admin/portal/invitations/{inv2}", None, "pm", 404)
    s, d = call("POST", "/portal/invitations/preview", {"token": token}, None, 200); check(d["data"]["email"] == "e2e-cnew@test.local" and d["data"]["role"] == "approver" and d["data"]["organizationName"].startswith("Contract Org"), "the invitation preview names the organization, role and address")
    call("POST", "/portal/invitations/preview", {"token": "x" * 43}, None, 410); call("POST", "/portal/invitations/preview", {"token": "short"}, None, 410)
    call("POST", "/portal/invitations/accept", {"token": token, "fullName": "Cleo New"}, None, 401)
    call("POST", "/portal/invitations/accept", {"token": token, "fullName": "Wrong Person"}, "cout", 403)
    call("POST", "/portal/invitations/accept", {"token": "short", "fullName": "Cleo New"}, "cnew", 410)
    call("POST", "/portal/invitations/accept", {"token": token, "fullName": " "}, "cnew", 422)
    call("POST", "/portal/invitations/accept", {"token": token, "fullName": "Cleo New"}, "cnew", 200)
    call("POST", "/portal/invitations/accept", {"token": token, "fullName": "Cleo New"}, "cnew", 410)
    s, d = call("GET", f"/admin/portal/organizations/{org}", None, "pm", 200); mid = d["data"]["members"][0]["id"]
    call("PATCH", f"/admin/portal/members/{mid}", {"role": "approver"}, "pm", 200); call("PATCH", f"/admin/portal/members/{mid}", {}, "pm", 422); call("PATCH", f"/admin/portal/members/{ZERO}", {"isActive": False}, "pm", 404)

    # projects, milestones and updates
    s, d = call("POST", "/admin/portal/projects", {"organizationId": org, "name": "Contract project", "summary": "Built by the contract test.", "startsOn": "2026-01-01", "targetDate": "2026-12-31", "managerId": pm_id}, "pm", 201); proj = d["data"]["id"]
    call("POST", "/admin/portal/projects", {"organizationId": org, "name": ""}, "pm", 422)
    call("GET", "/admin/portal/projects", None, "pm", 200); call("GET", f"/admin/portal/projects?organizationId={org}&status=planning&q=contract", None, "pm", 200); call("GET", "/admin/portal/projects?organizationId=bad", None, "pm", 422)
    call("GET", f"/admin/portal/projects/{proj}", None, "pm", 200); call("GET", f"/admin/portal/projects/{ZERO}", None, "pm", 404)
    call("PATCH", f"/admin/portal/projects/{proj}", {"status": "active"}, "pm", 200); call("PATCH", f"/admin/portal/projects/{proj}", {}, "pm", 422)
    s, d = call("POST", f"/admin/portal/projects/{proj}/milestones", {"title": "Sign-off", "requiresApproval": True, "status": "awaiting_approval", "dueOn": "2026-03-01"}, "pm", 201); ms1 = d["data"]["id"]
    s, d = call("POST", f"/admin/portal/projects/{proj}/milestones", {"title": "Build"}, "pm", 201); ms2 = d["data"]["id"]
    call("POST", f"/admin/portal/projects/{proj}/milestones", {"title": "x", "status": "approved"}, "pm", 422); call("POST", f"/admin/portal/projects/{ZERO}/milestones", {"title": "x"}, "pm", 404)
    call("PATCH", f"/admin/portal/milestones/{ms2}", {"description": "Build the thing"}, "pm", 200); call("PATCH", f"/admin/portal/milestones/{ZERO}", {"title": "x"}, "pm", 404)
    call("DELETE", f"/admin/portal/milestones/{ms2}", None, "pm", 204); call("DELETE", f"/admin/portal/milestones/{ms2}", None, "pm", 404)
    s, d = call("POST", f"/admin/portal/projects/{proj}/updates", {"title": "Week 1", "body": "We started.", "publish": False}, "pm", 201); upd = d["data"]["id"]
    call("POST", f"/admin/portal/projects/{proj}/updates", {"title": "", "body": ""}, "pm", 422); call("POST", f"/admin/portal/projects/{ZERO}/updates", {"title": "x", "body": "y"}, "pm", 404)
    check(call("GET", f"/portal/projects/{proj}", None, "cnew", 200)[1]["data"]["updates"] == [], "a draft is invisible to the client")
    call("PATCH", f"/admin/portal/updates/{upd}", {"publish": True}, "pm", 200); call("PATCH", f"/admin/portal/updates/{upd}", {}, "pm", 422); call("PATCH", f"/admin/portal/updates/{ZERO}", {"title": "x"}, "pm", 404)
    s, d = call("GET", f"/portal/projects/{proj}", None, "cnew", 200); check(len(d["data"]["updates"]) == 1 and d["data"]["yourRole"] == "approver", "a published update is visible, and the invited approver has the right role")
    # approval: the other organization's approver learns nothing; the right one succeeds once, and the record is then locked
    call("GET", f"/portal/projects/{proj}", None, "ca", 404)
    call("POST", f"/portal/milestones/{ms1}/approve", {"comment": "Looks good"}, "ca", 404)
    s, d = call("POST", f"/portal/milestones/{ms1}/approve", {"comment": "Looks good"}, "cnew", 200); check(d["data"]["status"] == "approved" and d["data"]["approvedBy"] == "Cleo New", "approval records who approved")
    call("POST", f"/portal/milestones/{ms1}/approve", {}, "cnew", 409)
    call("PATCH", f"/admin/portal/milestones/{ms1}", {"title": "Changed"}, "pm", 409); call("DELETE", f"/admin/portal/milestones/{ms1}", None, "pm", 409)
    call("POST", f"/portal/milestones/{ms1}/approve", {"comment": "x" * 1001}, "cnew", 422)
    check(sql("select count(*) from audit_logs where action = 'portal.milestone_approved' and client_actor_id is not null") == "1", "the approval is audited against the client")
    # removing access, then archiving
    call("PATCH", f"/admin/portal/members/{mid}", {"isActive": False}, "pm", 200)
    call("GET", "/portal/projects", None, "cnew", 403)
    call("PATCH", f"/admin/portal/organizations/{org}", {"status": "archived"}, "pm", 200)
    call("POST", f"/admin/portal/organizations/{org}/invitations", {"email": "x@y.co", "role": "member"}, "pm", 409)
    call("POST", "/admin/portal/projects", {"organizationId": org, "name": "Too late"}, "pm", 409)

    print("10e. client portal collaboration: documents, the discussion, change requests")
    DOC = b"%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n"
    s, d = call("GET", "/portal/projects", None, "ca", 200); pa = d["data"][0]["id"]
    upload = lambda who, project, title, share, approval, code, name="plan.pdf", data=DOC: call("POST", f"/admin/portal/projects/{project}/documents", None, who, code, parts=[("title", None, title.encode()), ("share", None, share.encode()), ("requiresApproval", None, approval.encode()), ("file", name, data)])
    s, d = upload("pm", pa, "Contract design pack", "true", "true", 201); doc = d["data"]["id"]
    check(d["data"]["shared"] is True and d["data"]["requiresApproval"] is True and "storage" not in json.dumps(d).lower(), "a shared document asks for approval and reveals no storage details")
    s, d = upload("pm", pa, "Staff only", "false", "false", 201); hidden = d["data"]["id"]
    upload("pm", pa, "x", "true", "false", 422, name="program.pdf", data=b"MZ\x90\x00" + b"\x00" * 300)
    upload("pm", ZERO, "x", "true", "false", 404)
    upload("pm", pa, "x", "true", "false", 413, data=DOC + b"x" * (5 * 1024 * 1024))
    s, d = call("GET", f"/portal/projects/{pa}", None, "ca", 200)
    check([x["id"] for x in d["data"]["documents"]] == [doc], "a client sees only the shared document")
    check(d["data"]["documents"][0]["canApprove"] is True and "Staff only" not in json.dumps(d), "the approver may approve it, and the staff-only one is invisible")
    call("GET", f"/portal/documents/{doc}/download", None, "ca", 200)
    st, hdr, raw = http("GET", f"/portal/documents/{doc}/download", None, TOKENS["ca"])
    check(raw == DOC.decode("latin-1") or raw.encode("latin-1", "surrogateescape") == DOC, "the download is exactly the uploaded file")
    hl = {str(k).lower(): v for k, v in dict(hdr).items()}  # header names are case-insensitive
    check(hl.get("content-disposition", "").startswith("attachment") and hl.get("x-content-type-options") == "nosniff" and hl.get("cache-control") == "no-store", f"a download is an attachment that cannot be sniffed or cached: {hl}")
    sb, _, rb = http("GET", f"/portal/documents/{doc}/download", None, TOKENS["cb"]); sz, _, rz = http("GET", f"/portal/documents/{ZERO}/download", None, TOKENS["cb"])
    check(sb == 404 and sz == 404 and rb == rz, "another organization's document looks exactly like a missing one")
    call("GET", f"/portal/documents/{hidden}/download", None, "ca", 404)
    call("GET", f"/admin/portal/documents/{hidden}/download", None, "pm", 200); call("GET", f"/admin/portal/documents/{ZERO}/download", None, "pm", 404)
    call("POST", f"/portal/documents/{doc}/approve", {}, "cm", 403); call("POST", f"/portal/documents/{doc}/approve", {}, "cb", 404)
    call("POST", f"/portal/documents/{doc}/approve", {"comment": "x" * 1001}, "ca", 422)
    s, d = call("POST", f"/portal/documents/{doc}/approve", {"comment": "Approved"}, "ca", 200); check(d["data"]["approvedBy"] == "Alex Approver", "approval records who approved")
    call("POST", f"/portal/documents/{doc}/approve", {}, "ca", 409)
    call("PATCH", f"/admin/portal/documents/{doc}", {"title": "x"}, "pm", 409); call("DELETE", f"/admin/portal/documents/{doc}", None, "pm", 409)
    s, d = call("PATCH", f"/admin/portal/documents/{hidden}", {"title": "Shared notes", "shared": True}, "pm", 200); check(d["data"]["shared"] is True, "sharing a document shows it to the client")
    call("PATCH", f"/admin/portal/documents/{hidden}", {}, "pm", 422); call("PATCH", f"/admin/portal/documents/{ZERO}", {"title": "x"}, "pm", 404)
    call("DELETE", f"/admin/portal/documents/{hidden}", None, "pm", 204); call("DELETE", f"/admin/portal/documents/{hidden}", None, "pm", 404)

    s, d = call("POST", f"/portal/projects/{pa}/messages", {"body": "Can we review on Friday?"}, "ca", 201); check(d["data"]["fromStaff"] is False and d["data"]["authorName"] == "Alex Approver", "a client message carries the client's name")
    call("POST", f"/portal/projects/{pa}/messages", {"body": " "}, "ca", 422)
    call("POST", f"/portal/projects/{ZERO}/messages", {"body": "hi"}, "ca", 404)
    s, d = call("POST", f"/admin/portal/projects/{pa}/messages", {"body": "Friday works."}, "pm", 201); check(d["data"]["fromStaff"] is True, "a staff message is marked as from staff")
    call("POST", f"/admin/portal/projects/{pa}/messages", {"body": ""}, "pm", 422); call("POST", f"/admin/portal/projects/{ZERO}/messages", {"body": "hi"}, "pm", 404)
    s, d = call("GET", f"/portal/projects/{pa}", None, "cm", 200); check([m["body"] for m in d["data"]["messages"]] == ["Can we review on Friday?", "Friday works."], "a colleague sees the same thread, oldest first")
    s, d = call("GET", f"/portal/projects/{pid_b}", None, "cb", 200); check(d["data"]["messages"] == [], "another organization never sees it")

    s, d = call("POST", f"/portal/projects/{pa}/change-requests", {"title": "Add a booking page", "description": "Patients should book online."}, "cm", 201); cr1 = d["data"]["id"]
    s, d = call("POST", f"/portal/projects/{pa}/change-requests", {"title": "Second idea", "description": "Another change."}, "ca", 201); cr2 = d["data"]["id"]
    call("POST", f"/portal/projects/{pa}/change-requests", {"title": "", "description": ""}, "ca", 422); call("POST", f"/portal/projects/{ZERO}/change-requests", {"title": "x", "description": "y"}, "ca", 404)
    call("PATCH", f"/admin/portal/change-requests/{cr1}", {"status": "declined"}, "pm", 422); call("PATCH", f"/admin/portal/change-requests/{ZERO}", {"status": "accepted"}, "pm", 404)
    call("PATCH", f"/admin/portal/change-requests/{cr1}", {"status": "under_review", "response": "Looking at cost."}, "pm", 200)
    s, d = call("PATCH", f"/admin/portal/change-requests/{cr1}", {"status": "accepted", "response": "Agreed."}, "pm", 200); check(d["data"]["decidedAt"] is not None, "a decision is timestamped")
    call("PATCH", f"/admin/portal/change-requests/{cr1}", {"status": "declined", "response": "no"}, "pm", 409)
    call("POST", f"/portal/change-requests/{cr1}/withdraw", None, "ca", 409)
    call("POST", f"/portal/change-requests/{cr2}/withdraw", None, "cb", 404)
    s, d = call("POST", f"/portal/change-requests/{cr2}/withdraw", None, "cm", 200); check(d["data"]["status"] == "withdrawn", "a colleague may withdraw an unanswered request")
    call("POST", f"/portal/change-requests/{cr2}/withdraw", None, "cm", 409); call("POST", f"/portal/change-requests/{ZERO}/withdraw", None, "ca", 404)
    call("PATCH", f"/admin/portal/change-requests/{cr2}", {"status": "accepted"}, "pm", 409)

    call("DELETE", f"/admin/leads/{lead2}", None, "sales", 403)
    call("DELETE", f"/admin/leads/{lead2}", None, "owner", 204)
    call("GET", f"/admin/leads/{lead2}", None, "owner", 404)
    call("GET", "/training/courses", None, None, 200)
    call("POST", "/training/registrations", {"fullName": "Ann Test", "email": "ann@example.test", "seats": 2, "consent": True}, None, 201)
    call("POST", "/training/registrations", {"seats": 0}, None, 422)
    course = {"slug": "contract-course", "title": "C", "summary": "S", "format": "online", "status": "published", "objectives": ["a"]}
    cid = call("POST", "/admin/academy/courses", course, "owner", 200)[1]["data"]["id"]
    call("POST", "/admin/academy/courses", course, "owner", 422)
    call("PATCH", f"/admin/academy/courses/{cid}", course, "editor", 200)
    sid = call("POST", f"/admin/academy/courses/{cid}/sessions", {"startsAt": "2031-01-01T09:00:00+03:00"}, "owner", 200)[1]["data"]["id"]
    call("GET", "/admin/academy/courses", None, "owner", 200)
    call("POST", "/training/registrations", {"courseSlug": "contract-course", "sessionId": sid, "fullName": "Bea Test", "email": "bea@example.test", "seats": 1, "consent": True}, None, 201)
    rid = call("GET", "/admin/academy/registrations", None, "sales", 200)[1]["data"][0]["id"]
    call("PATCH", f"/admin/academy/registrations/{rid}", {"status": "confirmed"}, "sales", 200)
    call("DELETE", f"/admin/academy/registrations/{rid}", None, "sales", 200)
    lid2 = call("POST", f"/admin/academy/courses/{cid}/lessons", {"title": "L", "body": "B", "resourceUrl": "https://example.com/a.pdf"}, "editor", 200)[1]["data"]["id"]
    eid = call("POST", f"/admin/academy/courses/{cid}/students", {"email": "e2e-ca@test.local"}, "sales", 200)
    eid = eid[1]["data"]["id"]
    check(call("GET", "/portal/learning", None, "ca", 200)[1]["data"][0]["lessons"][0]["completed"] is False, "an enrolled account sees the lesson")
    check(call("GET", "/portal/learning", None, "cb", 200)[1]["data"] == [], "another account sees no course")
    qid = call("POST", f"/admin/academy/lessons/{lid2}/questions", {"prompt": "Q", "options": ["a", "b"], "correct": 1}, "editor", 200)[1]["data"]["id"]
    seen = call("GET", "/portal/learning", None, "ca", 200)[1]["data"][0]["lessons"][0]["questions"][0]
    check("correct" not in seen, "students are never sent the right answer")
    call("POST", f"/portal/learning/lessons/{lid2}/complete", {"answers": {qid: 0}}, "ca", 422)
    call("POST", f"/portal/learning/lessons/{lid2}/complete", {}, "ca", 422)
    call("POST", f"/portal/learning/lessons/{lid2}/complete", {}, "cb", 404)
    call("POST", f"/portal/learning/lessons/{lid2}/complete", {"answers": {qid: 1}}, "ca", 200)
    call("DELETE", f"/admin/academy/questions/{qid}", None, "owner", 200)
    check(call("GET", "/admin/academy/students", None, "sales", 200)[1]["data"][0]["done"] == 1, "progress is counted once")
    cert = f"/admin/academy/enrolments/{eid}/certificate"
    call("POST", cert, {"fullName": "Ann Test"}, "owner", 422)  # no attendance yet
    call("PATCH", f"/admin/academy/enrolments/{eid}/attendance", {"attended": 2, "held": 4}, "sales", 200)
    call("POST", cert, {"fullName": "Ann Test"}, "owner", 422)  # 50% is not enough
    call("PATCH", f"/admin/academy/enrolments/{eid}/attendance", {"attended": 3, "held": 4}, "sales", 200)
    call("POST", cert, {"fullName": "Ann Test"}, "admin", 403)  # not the approver
    xid = call("POST", cert, {"fullName": "Ann Test"}, "owner", 200)[1]["data"]["id"]
    number = call("GET", "/portal/learning", None, "ca", 200)[1]["data"][0]["certificate"]
    check(call("GET", f"/certificates/{number}", None, None, 200)[1]["data"]["revoked"] is False, "a certificate can be checked")
    call("GET", "/certificates/PM-CERT-0000000000000000", None, None, 404)
    call("POST", f"/admin/academy/certificates/{xid}/revoke", {}, "owner", 200)
    check(call("GET", f"/certificates/{number}", None, None, 200)[1]["data"]["revoked"] is True, "revocation shows")
    call("DELETE", f"/admin/academy/enrolments/{eid}", None, "owner", 200)
    call("DELETE", f"/admin/academy/lessons/{lid2}", None, "owner", 200)
    import hashlib, hmac, json as js, threading
    import time as clock
    from http.server import BaseHTTPRequestHandler, HTTPServer

    class Provider(BaseHTTPRequestHandler):
        def log_message(self, *a): pass
        def reply(self):
            self.rfile.read(int(self.headers.get("Content-Length") or 0))
            out = js.dumps({"access_token": "t", "CheckoutRequestID": "ws_1", "ResultCode": "0", "id": "cs_1", "payment_intent": "pi_1", "url": "https://checkout.example/x"}).encode()
            self.send_response(200); self.end_headers(); self.wfile.write(out)
        do_GET = do_POST = reply

    fake = HTTPServer(("127.0.0.1", 9911), Provider)
    threading.Thread(target=fake.serve_forever, daemon=True).start()
    call("PATCH", f"/admin/academy/courses/{cid}", {**course, "priceKes": 1500}, "owner", 200)
    reg = call("POST", "/training/registrations", {"courseSlug": "contract-course", "fullName": "Pay Test", "email": "pay@example.test", "seats": 2, "consent": True}, None, 201)[1]["data"]["reference"]
    who = {"reference": reg, "email": "pay@example.test"}
    call("POST", "/payments", {**who, "email": "other@example.test", "phone": "0712345678"}, None, 404)
    started = call("POST", "/payments", {**who, "phone": "0712 345 678"}, None, 201)[1]["data"]
    check(started["method"] == "mpesa" and started["amountKes"] == 3000, "M-Pesa is the default and the server sets the amount")
    cb = {"Body": {"stkCallback": {"CheckoutRequestID": "ws_1", "CallbackMetadata": {"Item": [{"Name": "MpesaReceiptNumber", "Value": "ABC123"}]}}}}
    call("POST", "/payments/mpesa/wrong", cb, None, 404)
    call("POST", "/payments/mpesa/cbsecret", cb, None, 200)
    call("POST", "/payments", {**who, "method": "stripe"}, None, 409)
    call("POST", "/payments/stripe", {"type": "x"}, None, 400)  # unsigned
    regs = call("GET", "/admin/academy/registrations", None, "sales", 200)[1]["data"]
    check(any(g["reference"] == reg and g["paid"] for g in regs), "the registration shows as paid")

    # a correctly signed card event, sent raw so the signature matches the bytes
    body = js.dumps({"type": "checkout.session.completed", "data": {"object": {"id": "cs_unknown", "payment_status": "paid"}}}).encode()
    t = str(int(clock.time()))
    sig = hmac.new(b"whsec_test", t.encode() + b"." + body, hashlib.sha256).hexdigest()
    call("POST", "/payments/stripe", js.loads(body), None, 200, headers={"Stripe-Signature": f"t={t},v1={sig}"})
    pid = next(p["id"] for p in call("GET", "/portal/projects", None, "ca", 200)[1]["data"])
    base = f"/admin/portal/projects/{pid}/invoices"
    bill = {"description": "Design phase", "amountKes": 5000, "dueOn": "2031-01-31"}
    inv = call("POST", base, bill, "owner", 200)[1]["data"]["id"]
    other = call("POST", base, bill, "owner", 200)[1]["data"]["id"]
    call("GET", base, None, "owner", 200)
    check(len(call("GET", f"/portal/projects/{pid}/invoices", None, "ca", 200)[1]["data"]) == 2, "the client sees their invoices")
    call("GET", f"/portal/projects/{pid}/invoices", None, "cb", 404)
    call("POST", f"/portal/invoices/{inv}/pay", {"phone": "0712345678"}, "cb", 404)
    call("POST", f"/portal/invoices/{inv}/pay", {"method": "stripe"}, "ca", 201)
    body = js.dumps({"type": "checkout.session.completed", "data": {"object": {"id": "cs_1", "payment_status": "paid"}}}).encode()
    t = str(int(clock.time()))
    sig = hmac.new(b"whsec_test", t.encode() + b"." + body, hashlib.sha256).hexdigest()
    call("POST", "/payments/stripe", js.loads(body), None, 200, headers={"Stripe-Signature": f"t={t},v1={sig}"})
    check({i["id"]: i["status"] for i in call("GET", base, None, "owner", 200)[1]["data"]}[inv] == "paid", "a confirmed payment settles the invoice")
    call("POST", f"/portal/invoices/{inv}/pay", {"method": "stripe"}, "ca", 409)
    call("PATCH", f"/admin/portal/invoices/{other}", {"status": "void"}, "owner", 200)
    pays = call("GET", "/admin/payments", None, "owner", 200)[1]["data"]
    card = next(p for p in pays if p["provider"] == "stripe")
    mp = next(p for p in pays if p["provider"] == "mpesa")
    call("POST", f"/admin/payments/{mp['id']}/refund", {}, "owner", 422)
    call("POST", f"/admin/payments/{mp['id']}/refund", {"mpesaCode": "QWERTY1234"}, "owner", 200)
    call("POST", f"/admin/payments/{card['id']}/refund", {}, "owner", 200)
    call("POST", f"/admin/payments/{card['id']}/refund", {}, "owner", 404)
    check({i["id"]: i["status"] for i in call("GET", base, None, "owner", 200)[1]["data"]}[inv] == "void", "a refunded invoice is void")
    fake.shutdown()
    report = call("GET", "/admin/reports/business", None, "owner", 200)[1]["data"]
    check(len(report["months"]) == 12 and report["months"][-1]["receivedKes"] == 0, "the report covers a year and leaves refunded money out")
    text = call("GET", "/calendar/contract-calendar-token-0123456789", None, None, 200)[1]
    call("GET", "/calendar/wrong", None, None, 404)
    check(text.startswith("BEGIN:VCALENDAR") and "@example" not in text, "the feed is a calendar without email addresses")
    role = {"title": "Engineer", "location": "", "type": "", "summary": "", "applyUrl": ""}
    call("PUT", "/admin/settings/careers", {"roles": [role]}, "owner", 200)
    call("PUT", "/admin/settings/careers", {"roles": [{**role, "applyUrl": "javascript:x"}]}, "owner", 422)
    call("GET", "/admin/settings/careers", None, "admin", 200)
    check(call("GET", "/site/careers", None, None, 200)[1]["data"]["roles"][0]["title"] == "Engineer", "saved roles are public")
    call("PUT", "/admin/settings/careers", {"roles": []}, "owner", 200)
    home = {"heroTitle": "", "heroText": "", "ctaTitle": "", "ctaText": "", "hidden": ["process"]}
    call("PUT", "/admin/settings/home", home, "owner", 200)
    call("PUT", "/admin/settings/home", {**home, "hidden": ["nope"]}, "owner", 422)
    check(call("GET", "/admin/settings/home", None, "admin", 200)[1]["data"]["hidden"] == ["process"], "home settings are saved")
    check(call("GET", "/site/home", None, None, 200)[1]["data"]["hidden"] == ["process"], "and published")
    call("PUT", "/admin/settings/home", {**home, "hidden": []}, "owner", 200)

    # a paid single place turns into an enrolment for the account with that email, once
    call("POST", "/training/registrations", {"courseSlug": "contract-course", "fullName": "C A", "email": "e2e-ca@test.local", "seats": 1, "consent": True}, None, 201)
    check(call("GET", "/portal/learning", None, "ca", 200)[1]["data"] == [], "unpaid places do not enrol")
    call("DELETE", f"/admin/academy/sessions/{sid}", None, "owner", 200)
    print("11. who may do what (every admin operation, every kind of caller)")
    n = 0
    for (m, tpl), op in sorted(ops.items()):
        if not tpl.startswith("/admin"): continue
        path = tpl.replace("{id}", ZERO)
        allowed = set(op["x-roles"])
        check(op.get("security") == [{"staffToken": []}], f"{m} {tpl}: must declare the staff token as its security")
        for who in (None, "owner", "admin", "pm", "sales", "editor", "inactive", "client", "stranger", "ca"):
            s, _, _ = http(m, path, {} if m != "GET" else None, TOKENS.get(who) if who else None)
            n += 1
            if who is None: check(s == 401, f"{m} {tpl}: signed out should be 401, got {s}")
            elif {"pm": "project_manager"}.get(who, who) in allowed: check(s not in (401, 403), f"{m} {tpl}: {who} is listed in x-roles but was refused ({s})")
            else: check(s == 403, f"{m} {tpl}: {who} is not in x-roles and should get 403, got {s}")
    print(f"   {n} role checks")

    print("11b. who may use the client portal (every client operation, every kind of caller)")
    n2 = 0
    for (m, tpl), op in sorted(ops.items()):
        if not tpl.startswith("/portal"): continue
        path = tpl.replace("{id}", ZERO); aud = op.get("x-audience")
        if "security" not in op:  # the one operation that needs no account
            check(tpl == "/portal/invitations/preview", f"{m} {tpl}: only the invitation preview may be anonymous")
            continue
        check(op.get("security") == [{"clientToken": []}], f"{m} {tpl}: must declare the client token as its security")
        for who in (None, "owner", "pm", "stranger", "cout", "ca", "cm"):
            s, _, _ = http(m, path, {} if m != "GET" else None, TOKENS.get(who) if who else None)
            n2 += 1
            if who is None: check(s == 401, f"{m} {tpl}: signed out should be 401, got {s}")
            elif aud == "client-account": check(who not in ("ca", "cm") or s not in (401, 403), f"{m} {tpl}: {who} has an account and should not be refused ({s})")
            elif who in ("ca", "cm"): check(s not in (401, 403), f"{m} {tpl}: a client member should not be refused ({s})")
            else: check(s == 403, f"{m} {tpl}: {who} is not a client member and should get 403, got {s}")
    print(f"   {n2} client access checks")

    print("12. rate limit")
    port = "8099"
    envx = {**os.environ, "DATABASE_URL": DB_URL, "AI_SERVICE_URL": "http://127.0.0.1:8000", "AI_INTERNAL_TOKEN": "e2e-internal-token", "API_ENV": "development", "SUPABASE_JWT_SECRET": SECRET, "API_PORT": port, "RATE_LIMIT_PER_MIN": "2", "CHAT_RATE_LIMIT_PER_MIN": "2"}
    srv = subprocess.Popen([API_BIN], env=envx, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        for _ in range(40):
            try:
                if http("GET", "/health", base=f"http://localhost:{port}")[0] == 200: break
            except Exception: time.sleep(0.25)
        seen = []
        for i in range(5):
            status, hdrs, data = http("POST", "/inquiries", {}, base=f"http://localhost:{port}")
            seen.append(status)
            if status == 429:
                key = find_op("POST", "/inquiries"); covered[key].add(429)
                check("429" in ops[key]["responses"], "429 should be documented for /inquiries")
                for e in schema_errors({"$ref": "#/components/schemas/ErrorResponse"}, data): fail(f"429 body: {e}")
                check(hdrs.get("Retry-After") == "60", f"429 should carry Retry-After: 60, got {hdrs.get('Retry-After')}")
                check(data["error"]["code"] == "rate_limited", f"429 code should be rate_limited, got {data['error']['code']}")
                break
        check(429 in seen, f"five quick requests should hit a limit of 2 a minute, saw {seen}")
        # This second server has no storage configured, so attachments are off: say so clearly, and offer no picker.
        st, _, dd = http("POST", "/uploads", None, base=f"http://localhost:{port}", parts=[("file", "a.pdf", b"%PDF-1.4\n")])
        check(st == 503 and dd["error"]["code"] == "uploads_disabled", f"with no storage an upload should be 503 uploads_disabled, got {st} {dd}")
        covered.setdefault(find_op("POST", "/uploads"), set()).add(503)
        st, _, _ = http("GET", f"/media/{ZERO}", base=f"http://localhost:{port}")
        check(st == 404, f"with no storage no picture is served: {st}")
        st, _, dd = http("GET", "/uploads/config", base=f"http://localhost:{port}")
        check(st == 200 and dd["data"] == {"enabled": False}, f"with no storage the config should say disabled: {dd}")
    finally:
        srv.terminate(); srv.wait(timeout=10)

    print("13. coverage")
    missing = [f"{m} {t}" for (m, t), op in sorted(ops.items()) if not covered.get((m, t))]
    for x in missing: fail(f"never called: {x}")
    primary = []
    for (m, t), op in sorted(ops.items()):
        ok = [c for c in op["responses"] if c.startswith("2")]
        if ok and not (covered.get((m, t), set()) & {int(c) for c in ok}): primary.append(f"{m} {t} (never saw {ok})")
    for x in primary: fail(f"success response never exercised: {x}")
    total = sum(len(v) for v in covered.values())
    print(f"   {len(ops) - len(missing)} of {len(ops)} operations called; {total} distinct (operation, status) pairs seen")

    print()
    if fails:
        print(f"CONTRACT TEST FAILED: {len(fails)} problem(s)"); sys.exit(1)
    print("Contract test passed: the spec and the API agree.")

if __name__ == "__main__":
    main()
