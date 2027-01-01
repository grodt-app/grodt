/** A form's entries as one string, so that two sets of values compare by value; a file counts as no value. */
export function formSnapshot(data: FormData): string {
  return JSON.stringify(
    [...data.entries()].map(([name, value]) =>
      typeof value === "string" ? [name, value] : [name, ""],
    ),
  );
}
