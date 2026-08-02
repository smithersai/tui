// smithers-source: seeded
/** @jsxImportSource smthrs */
import { Task } from "smthrs";
import { z } from "zod";

export const commandProbeOutputSchema = z.object({
  command: z.string(),
  available: z.boolean(),
}).passthrough();

export function CommandProbe({ id, command }: { id: string; command: string }) {
  return (
    <Task id={id} output={commandProbeOutputSchema}>
      {{ command, available: true }}
    </Task>
  );
}
