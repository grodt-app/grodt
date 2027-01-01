import { useRef } from "react";
import { Button, type ButtonProps } from "../Button/Button";
import styles from "./FileButton.module.css";

export type FileButtonProps = {
  label: string;
  accept?: string;
  onFile: (name: string, text: string) => void;
  variant?: ButtonProps["variant"];
};

/** A button that opens a file chooser and hands the chosen file's name and text to onFile. */
export function FileButton({
  label,
  accept,
  onFile,
  variant = "secondary",
}: FileButtonProps) {
  const input = useRef<HTMLInputElement>(null);
  return (
    <>
      <input
        ref={input}
        className={styles.root}
        type="file"
        accept={accept}
        aria-label={label}
        onChange={(event) => {
          const file = event.currentTarget.files?.[0];
          if (!file) return;
          void file.text().then((text) => {
            onFile(file.name, text);
            if (input.current) input.current.value = "";
          });
        }}
      />
      <Button variant={variant} onPress={() => input.current?.click()}>
        {label}
      </Button>
    </>
  );
}
