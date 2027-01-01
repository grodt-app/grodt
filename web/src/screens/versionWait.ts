import type { ServerUpdate } from "../api.gen";

/**
 * What waiting after an update does next: keep waiting, reload onto the new web app, stop and show the answer, or give
 * up waiting. The answer is undefined while Grodt is down and its request fails.
 */
export function afterPoll(
  from: string,
  answer: ServerUpdate | undefined,
  waitedMs: number,
): "wait" | "reload" | "show" | "timeout" {
  if (answer === undefined || answer.updating)
    return waitedMs >= 180000 ? "timeout" : "wait";
  return answer.running !== from ? "reload" : "show";
}
