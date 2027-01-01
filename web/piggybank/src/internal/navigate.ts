import { type MouseEvent, useContext } from "react";
import { PiggyBankContext } from "#internal/context";

/** A link's click: follow it through the provider unless a modified or middle click keeps the browser's own behaviour. */
export function useLinkClick(
  to: string,
): (e: MouseEvent<HTMLAnchorElement>) => void {
  const navigate = useContext(PiggyBankContext)?.navigate;
  return (e) => {
    if (!navigate) return;
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey)
      return;
    e.preventDefault();
    navigate(to);
  };
}
