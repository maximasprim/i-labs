// Built-in defaults for the service pages. The website shows what staff manage in the admin area (it reads the API), and falls
// back to these when the API cannot be reached, so the site never goes blank. They are also the starting content that
// database migration 0009 loads. Nothing here claims prices, timelines, certifications, clients or results.
export type Faq = { question: string; answer: string };
export type Service = {
  slug: string;
  title: string;
  summary: string;
  category: string;
  problem: string;
  solution: string;
  items: string[]; // what we deliver
  tech: string[];
  faqs: Faq[];
  featured: boolean;
};

export const services: Service[] = [
  {
    "slug": "web-development",
    "title": "Web Design & Development",
    "summary": "Websites, web apps and portals built to convert and to last.",
    "category": "Build",
    "problem": "Many organizations have a website that looks fine but does not bring in enquiries, loads slowly on mobile connections, or is hard to update without a developer.",
    "solution": "We design and build websites and web applications around what your visitors need to do, with fast pages, content you can manage, and a clear path from a first visit to a first conversation.",
    "items": [
      "Corporate websites",
      "E-commerce platforms",
      "Web applications",
      "Progressive web apps",
      "Customer and partner portals",
      "Landing pages"
    ],
    "tech": [
      "Next.js",
      "React",
      "TypeScript",
      "Tailwind CSS"
    ],
    "faqs": [
      {
        "question": "Can you improve or rebuild our existing website?",
        "answer": "Yes. We can start with a review of what you have and propose either targeted improvements or a rebuild, so the work matches what is actually needed."
      },
      {
        "question": "Will we be able to update the content ourselves?",
        "answer": "That is part of the design conversation. We plan the areas you need to change and set them up so routine updates do not need a developer."
      },
      {
        "question": "Do you build online shops and customer portals?",
        "answer": "Yes. E-commerce, customer and partner portals and progressive web apps are part of this service. Tell us what people need to do and we will suggest the right shape."
      }
    ],
    "featured": true
  },
  {
    "slug": "custom-software",
    "title": "Custom Software Engineering",
    "summary": "Bespoke business software, SaaS platforms and integrations.",
    "category": "Build",
    "problem": "Off-the-shelf tools rarely fit the way an organization really works, so teams end up with spreadsheets, copy and paste and manual hand-offs.",
    "solution": "We build software around your actual workflow: the applications, integrations and automation that remove manual steps, delivered in small working releases you can use and give feedback on.",
    "items": [
      "Bespoke business applications",
      "SaaS platform development",
      "CRM and ERP solutions",
      "Workflow automation",
      "Enterprise applications",
      "API design and integrations"
    ],
    "tech": [
      "Go",
      "Python",
      "PostgreSQL"
    ],
    "faqs": [
      {
        "question": "Should we build or buy?",
        "answer": "Sometimes an existing product is the better answer. We can help you compare the options before you commit, and we will say so if buying is the better route."
      },
      {
        "question": "Can you connect to the systems we already use?",
        "answer": "Integrations with third-party services and existing systems are part of this service, as long as those systems offer a way to connect. We confirm what is possible during discovery."
      },
      {
        "question": "Who owns the software?",
        "answer": "Ownership and licensing terms are agreed in writing before work starts."
      }
    ],
    "featured": true
  },
  {
    "slug": "ai-ml",
    "title": "Artificial Intelligence & Machine Learning",
    "summary": "Practical AI: assistants, document intelligence and automation, deployed responsibly.",
    "category": "Data & AI",
    "problem": "Teams want to use AI but are unsure where it helps, how to keep their data safe, and how to tell whether an AI system is actually working.",
    "solution": "We help you choose the uses that are worth doing, then build them carefully: assistants, document processing and automations with human review, clear limits and checks on quality.",
    "items": [
      "AI assistants and chatbots",
      "LLM integrations",
      "Retrieval-augmented generation",
      "Document intelligence",
      "AI agents and automation",
      "Predictive analytics",
      "Evaluation and monitoring"
    ],
    "tech": [
      "LLM APIs",
      "Embeddings",
      "Vector search",
      "FastAPI"
    ],
    "faqs": [
      {
        "question": "Does our data go to an AI company?",
        "answer": "It depends on the design. We discuss the options with you, including what is sent to a provider, what is kept, and how to limit it, and choose an approach based on how sensitive the information is."
      },
      {
        "question": "Can AI be wrong?",
        "answer": "Yes. That is why we design for review, limits and monitoring, and why we tell you plainly what a system can and cannot be relied on to do."
      },
      {
        "question": "Do we need a lot of data to start?",
        "answer": "Not always. Many useful assistants and document tools work from the documents you already have. We will tell you early if a use needs more than you have."
      }
    ],
    "featured": true
  },
  {
    "slug": "system-architecture",
    "title": "System Engineering & Architecture",
    "summary": "Backends and architecture that stay reliable as you grow.",
    "category": "Secure & operate",
    "problem": "Systems that worked at the start can become slow, fragile and expensive to change as usage and features grow.",
    "solution": "We review and design the backend, data model and integrations so the system stays reliable as it grows, and we write down the decisions so your team can maintain it.",
    "items": [
      "Backend engineering",
      "Microservices and modular monoliths",
      "Distributed systems",
      "Database design",
      "System integrations",
      "Performance engineering",
      "Architecture reviews"
    ],
    "tech": [
      "Go",
      "PostgreSQL",
      "Redis"
    ],
    "faqs": [
      {
        "question": "Can you review our existing system?",
        "answer": "Yes. An architecture review looks at how the system is built and where it is likely to cause problems, and ends with prioritised recommendations."
      },
      {
        "question": "Do we need microservices?",
        "answer": "Often not. We recommend the simplest structure that meets your needs, such as a well organised single application, and only split things up when there is a clear reason."
      },
      {
        "question": "Will you work with our own developers?",
        "answer": "Yes. We can work alongside your team, review changes, or hand over documentation so they can carry on."
      }
    ],
    "featured": true
  },
  {
    "slug": "cybersecurity",
    "title": "Cybersecurity & Information Security",
    "summary": "Authorized, defensive security for your applications and data.",
    "category": "Secure & operate",
    "problem": "Security gaps are usually found after something goes wrong: weak access controls, unpatched software, unclear backups, and staff who have not been shown what to watch for.",
    "solution": "We provide authorized, defensive security work: assessments of your applications and setup, secure development, access and identity design, hardening, backup planning and awareness training.",
    "items": [
      "Security assessments",
      "Secure application development",
      "Vulnerability management",
      "Identity and access management",
      "Security hardening",
      "Backup and data protection",
      "Incident preparedness and awareness training"
    ],
    "tech": [
      "Secure SDLC",
      "IAM",
      "Hardening"
    ],
    "faqs": [
      {
        "question": "Do you test systems for weaknesses?",
        "answer": "Security assessments are done only with your written authorization and within an agreed scope. We do not test systems we are not authorized to test. We will discuss which kind of assessment fits your situation."
      },
      {
        "question": "Can you make us compliant with a standard?",
        "answer": "We can help you prepare and improve your practices. Compliance or certification is decided by the relevant auditor or authority, and we do not claim it on anyone's behalf."
      },
      {
        "question": "What happens if we have an incident?",
        "answer": "Incident preparedness is part of this service: planning who does what, how to contain a problem and how to recover. If you already have an incident, contact us and we will tell you honestly how we can help."
      }
    ],
    "featured": true
  },
  {
    "slug": "cloud-devops",
    "title": "Cloud Computing & DevOps",
    "summary": "Repeatable deployments, observability and recovery.",
    "category": "Secure & operate",
    "problem": "Releases are manual and risky, nobody is sure what is running where, and when something breaks it takes too long to find out why.",
    "solution": "We set up repeatable deployments, containerized environments, monitoring and recovery plans, so releases become routine and problems are noticed early.",
    "items": [
      "Cloud architecture",
      "CI/CD pipelines",
      "Docker environments",
      "Infrastructure as code",
      "Monitoring and observability",
      "Cost optimization",
      "Disaster recovery"
    ],
    "tech": [
      "Docker",
      "Linux",
      "GitHub Actions"
    ],
    "faqs": [
      {
        "question": "Which cloud platform do you use?",
        "answer": "We design for the platform that fits your needs and budget, and keep the setup portable where we can."
      },
      {
        "question": "Can you reduce our cloud costs?",
        "answer": "We can review what you are running and suggest savings. We do not promise a particular amount before looking at your usage."
      },
      {
        "question": "Do you handle backups and recovery?",
        "answer": "Yes. Designing and testing backup and recovery is part of the work, because a backup that has never been restored cannot be relied upon."
      }
    ],
    "featured": true
  },
  {
    "slug": "mobile-apps",
    "title": "Mobile Application Development",
    "summary": "Android, iOS and cross-platform apps backed by solid APIs.",
    "category": "Build",
    "problem": "Staff and customers expect to do things from their phones, but a mobile app is hard to get right across devices, networks and app stores.",
    "solution": "We build Android, iOS and cross-platform apps on top of a solid API, with attention to unreliable connections, payments, notifications and the app store process.",
    "items": [
      "Android and iOS apps",
      "Cross-platform apps",
      "API-driven platforms",
      "Payment and notification integrations",
      "Mobile-first business solutions"
    ],
    "tech": [
      "React Native",
      "REST APIs"
    ],
    "faqs": [
      {
        "question": "Native or cross-platform?",
        "answer": "It depends on what the app must do and on your budget. We explain the trade-offs and recommend one."
      },
      {
        "question": "Can the app work with a weak or no internet connection?",
        "answer": "When the use case needs it, we can design the app to keep working offline and to synchronize later."
      },
      {
        "question": "Do you handle publishing to the app stores?",
        "answer": "Yes. Preparing and submitting the app is part of delivery. Approval is decided by the stores, so we plan time for it."
      }
    ],
    "featured": true
  },
  {
    "slug": "data-analytics",
    "title": "Data Engineering & Analytics",
    "summary": "Clean pipelines and dashboards you can trust.",
    "category": "Data & AI",
    "problem": "Information sits in separate systems and spreadsheets, reports are built by hand, and nobody is quite sure the numbers are right.",
    "solution": "We build the pipelines that bring data together and clean it, and present it in dashboards and reports people can trust, with clear definitions and quality checks.",
    "items": [
      "Data pipelines",
      "Database engineering",
      "Business intelligence",
      "Reporting dashboards",
      "Data integration",
      "Data quality and governance"
    ],
    "tech": [
      "PostgreSQL",
      "Supabase",
      "Pipelines"
    ],
    "faqs": [
      {
        "question": "Can you combine data from several systems?",
        "answer": "Yes. Data integration and transformation are part of this service. We confirm during discovery how each source can be reached."
      },
      {
        "question": "Do we need a data warehouse?",
        "answer": "Not always. For many organizations a well designed database and a few reliable pipelines are enough. We recommend the simplest setup that answers your questions."
      },
      {
        "question": "How do you deal with data quality?",
        "answer": "We agree what each number means, check data as it arrives, and make problems visible instead of hiding them in a report."
      }
    ],
    "featured": true
  },
  {
    "slug": "ui-ux",
    "title": "UI/UX & Product Design",
    "summary": "Research-led design from first sketch to design system.",
    "category": "Build",
    "problem": "Software that is hard to use costs time: people make mistakes, avoid features, or ask for help with things that should be obvious.",
    "solution": "We learn how people actually work, design and test prototypes with them, and turn the result into a design system developers can build from.",
    "items": [
      "User research",
      "Wireframing and prototyping",
      "Design systems",
      "Interface design",
      "Usability improvements",
      "Product discovery"
    ],
    "tech": [
      "Design systems",
      "Prototyping"
    ],
    "faqs": [
      {
        "question": "Can you improve usability without a full redesign?",
        "answer": "Often yes. We can review the product, find the biggest problems and fix those first."
      },
      {
        "question": "Do you do user research?",
        "answer": "Yes. Research with the people who will use the product is part of this service, scaled to the size of the project."
      },
      {
        "question": "What do we receive at the end?",
        "answer": "Deliverables such as prototypes and design system documentation are agreed at the start."
      }
    ],
    "featured": true
  },
  {
    "slug": "it-consulting",
    "title": "IT Consulting & Digital Transformation",
    "summary": "Strategy, audits and roadmaps before you commit to a build.",
    "category": "Advise & train",
    "problem": "Before spending on a build, it is hard to know whether the plan is feasible, which option to choose, or what to do about systems that are getting old.",
    "solution": "We provide technology strategy, feasibility studies, audits and roadmaps, so decisions are made on evidence and you have a plan you can act on, with us or without us.",
    "items": [
      "Technology strategy",
      "Process modernization",
      "Feasibility studies",
      "Legacy modernization",
      "Technology audits",
      "Roadmaps and implementation planning"
    ],
    "tech": [
      "Architecture review",
      "Roadmapping"
    ],
    "faqs": [
      {
        "question": "Can we hire you for advice only?",
        "answer": "Yes. Advice and planning do not have to lead to a build."
      },
      {
        "question": "How do you approach legacy systems?",
        "answer": "We look at what the system does, how risky it is, and what a safe way forward looks like. That can mean replacing it, wrapping it, or improving it step by step."
      },
      {
        "question": "What do we get at the end?",
        "answer": "A written assessment and a prioritised plan. What is covered is agreed in advance."
      }
    ],
    "featured": true
  },
  {
    "slug": "training",
    "title": "AI & Software Training",
    "summary": "Upskill your team in AI, engineering and security awareness.",
    "category": "Advise & train",
    "problem": "Teams are asked to use AI and modern tools without being shown how to use them well and safely.",
    "solution": "We run practical training and workshops on AI adoption, software development and security awareness, shaped around your team's real work.",
    "items": [
      "Corporate AI adoption",
      "Software development training",
      "Engineering workshops",
      "Developer productivity with AI",
      "Cybersecurity awareness",
      "Technical upskilling"
    ],
    "tech": [
      "Workshops",
      "Curriculum design"
    ],
    "faqs": [
      {
        "question": "Can training be tailored to our team?",
        "answer": "Yes. We shape the content around the work your team actually does."
      },
      {
        "question": "Do you issue certificates?",
        "answer": "We do not issue certificates or claim accreditation unless there is an established, authorized process. Ask us what applies to a specific programme."
      },
      {
        "question": "Is training online or in person?",
        "answer": "Formats include corporate, online, in-person and workshop sessions. We agree the one that suits your team."
      }
    ],
    "featured": true
  },
  {
    "slug": "maintenance",
    "title": "Software Maintenance & Support",
    "summary": "Keep what you have running, secure and improving.",
    "category": "Secure & operate",
    "problem": "Software needs care after launch: bugs, updates, security fixes and small changes pile up, and without an owner they get neglected.",
    "solution": "We provide ongoing maintenance and support: fixing bugs, applying security updates, improving performance and adding features, so what you have keeps working.",
    "items": [
      "Ongoing maintenance",
      "Bug fixes",
      "Feature development",
      "Performance optimization",
      "Security updates",
      "Managed technical support"
    ],
    "tech": [
      "Monitoring",
      "CI/CD"
    ],
    "faqs": [
      {
        "question": "Can you maintain software you did not build?",
        "answer": "Often yes. We start with a review of the code and setup to see what is involved."
      },
      {
        "question": "How do we report a problem?",
        "answer": "We agree how to report problems, and what to expect in response, when the support arrangement starts."
      },
      {
        "question": "Do you offer monthly arrangements?",
        "answer": "Support arrangements are agreed individually. Tell us what you need and we will propose something that fits."
      }
    ],
    "featured": true
  }
];
