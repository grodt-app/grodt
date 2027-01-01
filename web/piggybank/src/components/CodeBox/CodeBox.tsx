import { useRef, useState } from "react";
import { Button } from "../Button/Button";
import styles from "./CodeBox.module.css";

export type CodeBoxProps = {
  label: string;
  text: string;
  copyLabel: string;
  copiedLabel: string;
  copyFailedLabel: string;
  onCopied?: () => void;
};

/**
 * A box of text to keep, such as an emergency kit: monospace, scrollable and selectable from the keyboard, with a
 * button that copies it and says whether it did.
 */
export function CodeBox({
  label,
  text,
  copyLabel,
  copiedLabel,
  copyFailedLabel,
  onCopied,
}: CodeBoxProps) {
  const pre = useRef<HTMLPreElement>(null);
  const [copied, setCopied] = useState(false);
  const [copyFailed, setCopyFailed] = useState(false);

  const copy = async () => {
    let ok = false;
    if (navigator.clipboard?.writeText) {
      try {
        await navigator.clipboard.writeText(text);
        ok = true;
      } catch {
        // The API exists but can still refuse outside a secure context: copy the selected text instead.
      }
    }
    if (
      !ok &&
      pre.current &&
      typeof document.createRange === "function" &&
      window.getSelection
    ) {
      const range = document.createRange();
      range.selectNodeContents(pre.current);
      const selection = window.getSelection();
      selection?.removeAllRanges();
      selection?.addRange(range);
      ok = document.execCommand("copy");
    }
    if (ok) {
      setCopied(true);
      setCopyFailed(false);
      onCopied?.();
    } else {
      setCopied(false);
      setCopyFailed(true);
    }
  };

  return (
    <>
      {/* biome-ignore lint/a11y/useAriaPropsSupportedByRole: the box names its text for screen readers. */}
      <pre
        ref={pre}
        className={styles.box}
        // biome-ignore lint/a11y/noNoninteractiveTabindex: the box scrolls and its text is selectable from the keyboard.
        tabIndex={0}
        aria-label={label}
      >
        {text}
      </pre>
      <div className={styles.actions}>
        <Button variant="secondary" onPress={copy}>
          {copyLabel}
        </Button>
        <span role="status" className={styles.status}>
          {copied ? copiedLabel : copyFailed ? copyFailedLabel : ""}
        </span>
      </div>
    </>
  );
}
