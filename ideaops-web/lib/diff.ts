export type DiffLine = {
  type: "added" | "removed" | "same";
  text: string;
  oldLine: number | null;
  newLine: number | null;
};

export function diffLines(before: string, after: string): DiffLine[] {
  const oldLines = before.split("\n");
  const newLines = after.split("\n");
  const table = Array.from({ length: oldLines.length + 1 }, () =>
    new Array<number>(newLines.length + 1).fill(0),
  );

  for (let i = oldLines.length - 1; i >= 0; i -= 1) {
    for (let j = newLines.length - 1; j >= 0; j -= 1) {
      table[i][j] =
        oldLines[i] === newLines[j]
          ? table[i + 1][j + 1] + 1
          : Math.max(table[i + 1][j], table[i][j + 1]);
    }
  }

  const raw: DiffLine[] = [];
  let i = 0;
  let j = 0;

  while (i < oldLines.length && j < newLines.length) {
    if (oldLines[i] === newLines[j]) {
      raw.push({
        type: "same",
        text: oldLines[i],
        oldLine: i + 1,
        newLine: j + 1,
      });
      i += 1;
      j += 1;
    } else if (table[i + 1][j] >= table[i][j + 1]) {
      raw.push({
        type: "removed",
        text: oldLines[i],
        oldLine: i + 1,
        newLine: null,
      });
      i += 1;
    } else {
      raw.push({
        type: "added",
        text: newLines[j],
        oldLine: null,
        newLine: j + 1,
      });
      j += 1;
    }
  }
  while (i < oldLines.length) {
    raw.push({
      type: "removed",
      text: oldLines[i],
      oldLine: i + 1,
      newLine: null,
    });
    i += 1;
  }
  while (j < newLines.length) {
    raw.push({
      type: "added",
      text: newLines[j],
      oldLine: null,
      newLine: j + 1,
    });
    j += 1;
  }

  const result: DiffLine[] = [];
  let index = 0;

  while (index < raw.length) {
    if (raw[index].type === "same") {
      result.push(raw[index]);
      index += 1;
      continue;
    }
    const removed: DiffLine[] = [];
    const added: DiffLine[] = [];

    while (index < raw.length && raw[index].type !== "same") {
      if (raw[index].type === "removed") removed.push(raw[index]);
      else added.push(raw[index]);
      index += 1;
    }
    for (
      let pair = 0;
      pair < Math.max(removed.length, added.length);
      pair += 1
    ) {
      if (removed[pair]) result.push(removed[pair]);
      if (added[pair]) result.push(added[pair]);
    }
  }

  return result;
}
