import { type ReactNode, useId } from "react";
import { useLinkClick } from "#internal/navigate";
import { usePointerFocus } from "#internal/pointerFocus";
import { fieldMessage, useValidityMessage } from "#internal/validity";
import { Icon } from "../Icon/Icon";
import { Switch } from "../Switch/Switch";
import styles from "./GroupRow.module.css";

type GroupRowBase = {
  label: string;
  hint?: string;
  avatar?: ReactNode;
  error?: string;
};

type GroupRowEnd =
  | {
      value: string;
      to?: never;
      onPress?: never;
      select?: never;
      input?: never;
      toggle?: never;
      tick?: never;
    }
  | {
      value?: string;
      to: string;
      onPress?: never;
      select?: never;
      input?: never;
      toggle?: never;
      tick?: never;
    }
  | {
      value?: string;
      onPress: () => void;
      to?: never;
      select?: never;
      input?: never;
      toggle?: never;
      tick?: never;
    }
  | {
      value?: never;
      select: {
        name: string;
        value: string;
        options: [string, string][];
        onChange: (value: string) => void;
        disabled?: boolean;
        required?: boolean;
      };
      to?: never;
      onPress?: never;
      input?: never;
      toggle?: never;
      tick?: never;
    }
  | {
      value?: never;
      input: {
        name: string;
        value: string;
        onChange: (value: string) => void;
        type?: "text" | "password" | "time" | "number";
        placeholder?: string;
        autoComplete?: string;
        required?: boolean;
        maxLength?: number;
        inputMode?:
          | "none"
          | "text"
          | "decimal"
          | "numeric"
          | "tel"
          | "search"
          | "email"
          | "url";
        pattern?: string;
        /** Text shown after the input at its end, such as a currency code. */
        unit?: string;
        /** The message a value the input's pattern refuses says, instead of the browser's own. */
        formatMessage?: string;
      };
      to?: never;
      onPress?: never;
      select?: never;
      toggle?: never;
      tick?: never;
    }
  | {
      value?: never;
      toggle: {
        checked: boolean;
        onChange: (checked: boolean) => void;
        name?: string;
        disabled?: boolean;
      };
      to?: never;
      onPress?: never;
      select?: never;
      input?: never;
      tick?: never;
    }
  | {
      value?: never;
      tick: {
        selected: boolean;
        onSelect: () => void;
        name?: string;
        value?: string;
      };
      to?: never;
      onPress?: never;
      select?: never;
      input?: never;
      toggle?: never;
    };

export type GroupRowProps = GroupRowBase & GroupRowEnd;

/**
 * One row of a group: its label and optional hint, and the one control at its end. A typed value the browser refuses
 * says its message under the row once the input is left, unless the form's own error says otherwise; an input may
 * name a unit after it.
 */
export function GroupRow(props: GroupRowProps) {
  const { label, hint, avatar, error } = props;
  const hintId = useId();
  const errorId = useId();
  const validity = useValidityMessage({ value: props.input?.value });
  const pointerFocus = usePointerFocus();
  const message = fieldMessage(error, validity.shown);
  const describedBy = message !== undefined ? errorId : undefined;
  const withHint =
    [hint !== undefined ? hintId : null, describedBy]
      .filter(Boolean)
      .join(" ") || undefined;
  const onClick = useLinkClick(props.to ?? "");
  const labelled = (
    <>
      {avatar}
      <span className={styles.label}>
        {label}
        {hint !== undefined && (
          <span className={styles.hint} id={hintId}>
            {hint}
          </span>
        )}
      </span>
    </>
  );
  const withError = (row: ReactNode) => (
    <>
      {row}
      {message !== undefined && (
        <p className={styles.error} id={errorId}>
          {message}
        </p>
      )}
    </>
  );

  if (props.toggle !== undefined) {
    const toggle = props.toggle;
    return withError(
      // biome-ignore lint/a11y/noLabelWithoutControl: the switch is inside the label
      <label className={styles.root} data-pressable="true">
        {labelled}
        <Switch
          checked={toggle.checked}
          onChange={toggle.onChange}
          label={label}
          name={toggle.name}
          disabled={toggle.disabled}
          describedBy={withHint}
          invalid={message !== undefined}
        />
      </label>,
    );
  }

  if (props.tick !== undefined) {
    const tick = props.tick;
    return withError(
      <label className={styles.root} data-pressable="true">
        {labelled}
        <input
          className={styles.radio}
          type="radio"
          name={tick.name}
          value={tick.value}
          aria-label={label}
          aria-describedby={describedBy}
          checked={tick.selected}
          onChange={tick.onSelect}
        />
        <span className={styles.tick}>
          <Icon name="tick" size="tick" />
        </span>
      </label>,
    );
  }

  if (props.select !== undefined) {
    const select = props.select;
    return withError(
      <label className={styles.root} data-pressable="true">
        {labelled}
        <select
          className={styles.select}
          name={select.name}
          aria-label={label}
          aria-describedby={describedBy}
          aria-invalid={message !== undefined ? true : undefined}
          value={select.value}
          disabled={select.disabled}
          required={select.required}
          onChange={(event) => select.onChange(event.target.value)}
          {...pointerFocus}
        >
          {select.options.map(([value, text]) => (
            <option key={value} value={value}>
              {text}
            </option>
          ))}
        </select>
        <span className={styles.chevron}>
          <Icon name="chevron-down" size="tick" />
        </span>
      </label>,
    );
  }

  if (props.input !== undefined) {
    const input = props.input;
    const field = (
      <input
        ref={validity.ref}
        className={styles.input}
        name={input.name}
        type={input.type ?? "text"}
        inputMode={input.inputMode}
        pattern={input.pattern}
        aria-label={label}
        aria-describedby={withHint}
        aria-invalid={message !== undefined ? true : undefined}
        value={input.value}
        placeholder={input.placeholder}
        autoComplete={input.autoComplete}
        required={input.required}
        maxLength={input.maxLength}
        onChange={(event) => input.onChange(event.target.value)}
        onBlur={validity.onBlur}
        onInvalid={(event) => {
          if (input.formatMessage !== undefined)
            event.currentTarget.setCustomValidity(input.formatMessage);
        }}
        onInput={(event) => {
          event.currentTarget.setCustomValidity("");
          validity.onInput(event);
        }}
      />
    );
    return withError(
      // biome-ignore lint/a11y/noLabelWithoutControl: the input is inside the label
      <label className={styles.root} data-pressable="true">
        {labelled}
        {input.unit ? (
          <span className={styles.control}>
            {field}
            <span className={styles.unit}>{input.unit}</span>
          </span>
        ) : (
          field
        )}
      </label>,
    );
  }

  if (props.to !== undefined) {
    const value = props.value;
    return withError(
      <a
        className={styles.root}
        data-pressable="true"
        href={props.to}
        aria-describedby={describedBy}
        onClick={onClick}
      >
        {labelled}
        {value !== undefined && <span className={styles.value}>{value}</span>}
        <span className={styles.chevron}>
          <Icon name="chevron-right" size="tick" />
        </span>
      </a>,
    );
  }

  if (props.onPress !== undefined) {
    const value = props.value;
    return withError(
      <button
        className={styles.root}
        data-pressable="true"
        type="button"
        aria-describedby={describedBy}
        onClick={props.onPress}
      >
        {labelled}
        {value !== undefined && <span className={styles.value}>{value}</span>}
        <span className={styles.chevron}>
          <Icon name="chevron-right" size="tick" />
        </span>
      </button>,
    );
  }

  return withError(
    <div className={styles.root}>
      {labelled}
      <span className={styles.value}>{props.value}</span>
    </div>,
  );
}
