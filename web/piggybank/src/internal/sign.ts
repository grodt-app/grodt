/** A text's one leading `+`, `-` (hyphen-minus) or `−` (U+2212), and the rest; `["", text]` when there is none. */
export function splitSign(text: string): [string, string] {
  return /^[+\u2212-]/.test(text) ? [text[0], text.slice(1)] : ["", text];
}
