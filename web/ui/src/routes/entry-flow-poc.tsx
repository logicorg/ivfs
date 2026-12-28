import { createFileRoute } from "@tanstack/react-router"

import { EntryFlowPoc } from "@/components/entry-flow-poc"

export const Route = createFileRoute("/entry-flow-poc")({
  component: EntryFlowPoc,
})
