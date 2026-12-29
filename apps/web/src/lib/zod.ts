import { z } from "zod";

// zod 4 normally tests whether the browser allows `new Function` so it can compile faster validators. This site's Content Security
// Policy deliberately forbids that, and the browser reports the (caught) test as a policy violation on every page that validates a
// form. Turning the optimisation off skips the test: validation behaves identically, only a little slower on very large inputs, and
// the policy stays strict. Every schema in the project imports `z` from here so this is set before any of them runs.
z.config({ jitless: true });

export { z };
