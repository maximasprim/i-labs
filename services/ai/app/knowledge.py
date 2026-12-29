"""Approved company knowledge. The assistant may only describe what is listed here.

Service and industry facts come from app/knowledge_data.json, generated from the website's own data
(scripts/sync_knowledge.py). A test fails if the two drift apart.
"""
import json
import pathlib

_DATA = json.loads((pathlib.Path(__file__).parent / "knowledge_data.json").read_text())

COMPANY = (
    "PriMus Solutions is a software engineering, AI and digital transformation company. "
    "It helps startups, SMEs, institutions and NGOs take an idea to a deployed, secured and maintained digital solution."
)

# Words that suggest a service. Matching is deterministic and independent of any LLM.
KEYWORDS = {
    "web-development": ["website", "web app", "ecommerce", "e-commerce", "landing", "portal", "pwa", "online store"],
    "custom-software": ["crm", "erp", "saas", "automate", "automation", "workflow", "api", "integration", "custom software"],
    "ai-ml": ["ai", "chatbot", "llm", "rag", "agent", "machine learning", "predict", "assistant"],
    "system-architecture": ["architecture", "microservice", "backend", "scale", "database", "performance"],
    "cybersecurity": ["security", "vulnerability", "backup", "access control", "hardening", "hacked", "breach"],
    "cloud-devops": ["cloud", "devops", "ci/cd", "docker", "deploy", "monitoring", "hosting"],
    "mobile-apps": ["mobile", "android", "ios", "app"],
    "data-analytics": ["data", "dashboard", "report", "analytics", "pipeline"],
    "ui-ux": ["design", "prototype", "ux", "ui", "wireframe"],
    "it-consulting": ["modernize", "legacy", "strategy", "audit", "roadmap", "transformation"],
    "training": ["training", "workshop", "upskill", "learn", "course"],
    "maintenance": ["maintenance", "support", "bug", "fix", "update"],
}

SERVICES = [{**s, "keywords": KEYWORDS[s["slug"]]} for s in _DATA["services"]]
INDUSTRIES = _DATA["industries"]
BUILDER = _DATA["builder"]
PROCESS = ["Discover", "Define", "Design", "Build", "Validate", "Deploy", "Improve"]

STATIC_PAGES = {"/start-a-project", "/project-builder", "/contact", "/about", "/industries", "/services"}
ALLOWED_PATHS = STATIC_PAGES | {f"/services/{s['slug']}" for s in SERVICES} | {f"/industries/{i['slug']}" for i in INDUSTRIES}

DISCLOSURE = "This assistant is AI-generated. Suggestions are preliminary and are not a quote or commitment."
