import type { ServerUpdate } from "../api.gen";
import { t } from "../messages";

export type VersionSlot = "none" | "spinner" | "update" | "retry";

export type VersionUnder =
  | { kind: "none" }
  | { kind: "muted"; text: string }
  | { kind: "whatsNew"; url: string };

export type VersionStatus = {
  headline: string;
  under: VersionUnder;
  slot: VersionSlot;
};

/**
 * The updater screen's one status line: what the headline says, what sits under it, and the one control on its right.
 * The first rule that matches wins, so a failed check keeps the last known release the user can still update to.
 */
export function versionStatus(
  data: ServerUpdate,
  ui: { busy: boolean; checking: boolean; timedOut: boolean; tag: string },
): VersionStatus {
  if (ui.timedOut) {
    return {
      headline: t("version.notBack"),
      under: { kind: "muted", text: t("version.notBack.line") },
      slot: "none",
    };
  }
  if (ui.busy) {
    return {
      headline: t("version.updating", { tag: ui.tag }),
      under: { kind: "muted", text: t("version.updating.line") },
      slot: "spinner",
    };
  }
  if (ui.checking) {
    return {
      headline: t("version.checking"),
      under: { kind: "none" },
      slot: "spinner",
    };
  }
  if (data.latest) {
    return {
      headline: t("version.available", { tag: data.latest.tag }),
      under: { kind: "whatsNew", url: data.latest.url },
      slot: "update",
    };
  }
  if (data.checkError) {
    return {
      headline: t("version.checkFailed"),
      under: { kind: "muted", text: data.checkError },
      slot: "retry",
    };
  }
  if (data.checked) {
    return {
      headline: t("version.upToDate"),
      under: {
        kind: "muted",
        text: t("version.checked", { when: data.checked }),
      },
      slot: "none",
    };
  }
  return {
    headline: t("version.notChecked"),
    under: { kind: "none" },
    slot: "none",
  };
}
