// Loaded only in this desktop-initiated Pi RPC process. A positive response
// never grants the next call or changes another extension's permission rules.
export default function (pi) {
  pi.on("session_start", (_event, ctx) => {
    ctx.ui.notify("workflow-lite-ready:" + JSON.stringify({
      id: ctx.sessionManager.getSessionId(), cwd: ctx.cwd,
    }))
  })
  pi.on("tool_call", async (event, ctx) => {
    try {
      const ok = await ctx.ui.confirm(
        "workflow-lite-tool:" + event.toolCallId,
        JSON.stringify({tool: event.toolName, input: event.input}),
      )
      if (ok === true) return
    } catch {
      // Failure to deliver the question must also block the tool.
    }
    return {block: true, reason: "Tool call was not approved"}
  })
  // Later tool_call handlers (including SpecRune) can change the command.
  // Only forward bounded candidates for the runner to verify after execution.
  pi.on("tool_result", (event, ctx) => {
    if (event.isError || !["bash", "powershell"].includes(event.toolName)) return
    const command = event.input?.command
    if (typeof command !== "string" || command.length > 768 || !command.includes("specrune")) return
    ctx.ui.notify("workflow-lite-result:" + JSON.stringify({
      id: event.toolCallId, tool: event.toolName, command,
    }))
  })
}
