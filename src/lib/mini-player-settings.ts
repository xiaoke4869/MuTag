export const miniBackgrounds = [
  { value: "flow", label: "流动色彩" },
  { value: "artwork", label: "封面柔焦" },
  { value: "gradient", label: "静态渐变" },
  { value: "solid", label: "纯色" },
] as const;

export function miniBackground(value: unknown) {
  return miniBackgrounds.find(option => option.value === value)?.value ?? "flow";
}
