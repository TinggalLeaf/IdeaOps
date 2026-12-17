/** 项目编号：种子项目为 p-1 → IDEA-1，新建项目取时间戳末 6 位。 */
export function projectCode(id: string) {
  const digits = id.replace(/^p-/, "");

  return `IDEA-${digits.length > 6 ? digits.slice(-6) : digits}`;
}
