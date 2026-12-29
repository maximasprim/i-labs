// The technology catalogue shown on the home page. These are examples of capability, not a claim that every technology is used
// in every project. Built-in defaults: the website shows what staff manage in the admin area and falls back to these.
export type TechGroup = { group: string; items: string[] };

export const technologyGroups: TechGroup[] = [
  {
    "group": "Frontend",
    "items": [
      "Next.js",
      "React",
      "TypeScript",
      "Tailwind CSS"
    ]
  },
  {
    "group": "Backend",
    "items": [
      "Go",
      "Python",
      "FastAPI",
      "Node.js"
    ]
  },
  {
    "group": "Data",
    "items": [
      "PostgreSQL",
      "Supabase",
      "Redis",
      "Data pipelines"
    ]
  },
  {
    "group": "AI",
    "items": [
      "LLM APIs",
      "Embeddings",
      "Vector search",
      "RAG",
      "Evaluation"
    ]
  },
  {
    "group": "Infrastructure",
    "items": [
      "Docker",
      "Linux",
      "CI/CD",
      "Observability"
    ]
  },
  {
    "group": "Security",
    "items": [
      "Secure development",
      "Identity management",
      "Application security"
    ]
  }
];
