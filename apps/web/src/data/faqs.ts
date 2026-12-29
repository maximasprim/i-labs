import type { Faq } from "./services";

// General questions, shown on the contact page. Built-in defaults: the website shows what staff manage in the admin area
// and falls back to these when the API cannot be reached.
export const generalFaqs: Faq[] = [
  {
    "question": "How does a project start?",
    "answer": "You send a project inquiry or book a consultation. Our team reads it, and we arrange a conversation to understand your goals before proposing anything."
  },
  {
    "question": "Can you tell me the price straight away?",
    "answer": "Not responsibly. A useful estimate needs an understanding of the scope, so any budget or timeline guidance is preliminary until the team has reviewed your project. Our AI assistant does not quote prices either."
  },
  {
    "question": "Who do you work with?",
    "answer": "Startups, small and medium businesses, larger organizations, NGOs, schools and public institutions, in Kenya and internationally."
  },
  {
    "question": "Can I begin with something small?",
    "answer": "Yes. We can scope a discovery phase or a first release before you commit to anything larger."
  },
  {
    "question": "How is my information handled?",
    "answer": "Information you send us is handled as described in our Privacy Policy. Please do not send passwords or other sensitive details in a first message."
  },
  {
    "question": "Do you work with clients in other countries?",
    "answer": "Yes. Remote collaboration is a normal way for us to work, with meetings arranged across time zones."
  }
];
