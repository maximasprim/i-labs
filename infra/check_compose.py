#!/usr/bin/env python3
"""Checks infra/docker-compose.yml against the code, because a mistake there only shows up on a real server.

  python3 infra/check_compose.py            (needs PyYAML)

It fails if a service is missing a setting its code reads, if a secret reaches a service that should not have it,
if a service still receives the whole .env file, if the AI service is published to the host, or if the compose file
uses a setting that .env.example does not document.
"""
import re, sys, pathlib
import yaml

ROOT = pathlib.Path(__file__).resolve().parent.parent
compose = yaml.safe_load((ROOT / "infra/docker-compose.yml").read_text())["services"]
problems: list[str] = []

def read(globs, pattern, skip_tests=True):
    found = set()
    for g in globs:
        for f in ROOT.glob(g):
            if f.is_file() and not (skip_tests and re.search(r"(test|_test)\.|/tests?/|\.test\.", str(f))):
                found |= set(re.findall(pattern, f.read_text(errors="ignore")))
    return found

# What each service's code reads from its environment.
reads = {
    "web": read(["apps/web/src/**/*.ts", "apps/web/src/**/*.tsx", "apps/web/next.config.mjs", "apps/web/csp.mjs"], r"process\.env\.([A-Z][A-Z0-9_]+)"),
    "api": read(["services/api/internal/**/*.go", "services/api/cmd/**/*.go"], r'(?:get|atoi|atoiMin|atoiRange|Getenv)\(\s*"([A-Z][A-Z0-9_]+)"'),
}
ai = read(["services/ai/app/*.py"], r'(?:env\.get|_int|_float|_bool|environ\.get)\(\s*(?:env,\s*)?"([A-Z][A-Z0-9_]+)"')
cfg = (ROOT / "services/ai/app/config.py").read_text()
ai |= set(re.findall(r'"(?:gemini|openai|anthropic)":\s*"([A-Z_]+_API_KEY)"', cfg))
ai |= {f"{p.upper()}_MODEL" for p in re.findall(r'"(gemini|openai|anthropic)":\s*"[^"]*",?', cfg.split("DEFAULT_MODELS")[1].split("}")[0])}
reads["ai"] = ai

# Settings that are only for local development or for tests, so a deployed service must not receive them.
dev_only = {"ADMIN_DEV_LOGIN", "TEST_DATABASE_URL", "NODE_ENV", "REVALIDATE_SECRET_UNUSED"}

def provided(name):
    s = compose[name]
    env = s.get("environment", {})
    env = set(env.keys()) if isinstance(env, dict) else {e.split("=")[0] for e in env}
    args = s.get("build", {}).get("args", {}) if isinstance(s.get("build"), dict) else {}
    return env, set(args or {})

for name, svc in compose.items():
    if "env_file" in svc:
        problems.append(f"{name}: receives a whole env_file, so it gets every secret. List only what it needs under environment.")
    env, args = provided(name)
    for var in sorted(reads.get(name, set()) - dev_only):
        if var not in env | args:
            problems.append(f"{name}: the code reads {var} but compose does not pass it")
    for var in sorted(env | args):
        if var not in reads.get(name, set()) and var not in {"API_BASE_URL", "AI_SERVICE_URL"}:
            problems.append(f"{name}: compose passes {var} but nothing in {name} reads it")
    for var in sorted((env | args) & dev_only):
        problems.append(f"{name}: development-only setting {var} must not be passed")

# Which service may hold which secret.
owners = {
    "DATABASE_URL": {"api"}, "RESEND_API_KEY": {"api"}, "SUPABASE_JWT_SECRET": {"api"}, "SUPABASE_JWKS_URL": {"api"},
    "GEMINI_API_KEY": {"ai"}, "OPENAI_API_KEY": {"ai"}, "ANTHROPIC_API_KEY": {"ai"},
    "AI_INTERNAL_TOKEN": {"api", "ai"}, "REVALIDATE_SECRET": {"web"}, "SUPABASE_ANON_KEY": {"web"},
    "SUPABASE_SERVICE_ROLE_KEY": {"api"},
}
for name in compose:
    env, args = provided(name)
    for var in sorted(env | args):
        if var in owners and name not in owners[var]:
            who = ", ".join(sorted(owners[var])) or "nobody"
            problems.append(f"{name}: must not receive {var} (only {who} should)")

if "ports" in compose.get("ai", {}):
    problems.append("ai: is published to the host with ports; use expose so only the other services can reach it")

# Every ${VARIABLE} in compose must be documented in .env.example.
text = "\n".join(l for l in (ROOT / "infra/docker-compose.yml").read_text().splitlines() if not l.lstrip().startswith("#"))
used = set(re.findall(r"\$\{([A-Z][A-Z0-9_]+)", text))
documented = set(re.findall(r"^#?\s*([A-Z][A-Z0-9_]+)=", (ROOT / ".env.example").read_text(), re.M))
for var in sorted(used - documented):
    problems.append(f"{var} is used in compose but not documented in .env.example")

if problems:
    print("Compose check FAILED:\n  " + "\n  ".join(problems)); sys.exit(1)
print(f"Compose check passed: {', '.join(f'{n} ({len(provided(n)[0] | provided(n)[1])} settings)' for n in compose)}")
