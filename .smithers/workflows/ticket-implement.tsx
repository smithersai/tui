// smithers-source: seeded
// smithers-display-name: Ticket Implement
/** @jsxImportSource smthrs */
import { createSmithers } from "smthrs";
import { z } from "zod";
import { pickAgent, roleChains } from "../agents";
import { ValidationLoop, implementOutputSchema, validateOutputSchema } from "../components/ValidationLoop";
import { reviewOutputSchema } from "../components/Review";

const { Workflow, smithers } = createSmithers({
  implement: implementOutputSchema,
  validate: validateOutputSchema,
  review: reviewOutputSchema,
});

export default smithers((ctx) => (
  <Workflow name="ticket-implement">
    <ValidationLoop
      idPrefix="ticket"
      prompt={ctx.input.prompt ?? "Implement the provided ticket."}
      implementAgents={roleChains.implement}
      validateAgents={roleChains.validate}
      reviewAgents={roleChains.review}
    />
  </Workflow>
));
