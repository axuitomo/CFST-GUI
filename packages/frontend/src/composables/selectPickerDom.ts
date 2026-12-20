// 跨端 select 浮层/抽屉的 DOM 选项读取与标题解析。
import { L } from "../lib/i18n";

export interface AndroidSelectOption {
  disabled: boolean;
  label: string;
  selected: boolean;
  value: string;
}

export function extractSelectOptions(selectElement: HTMLSelectElement): AndroidSelectOption[] {
  return Array.from(selectElement.options)
    .filter((option) => !(option.disabled && option.value === ""))
    .map((option) => ({
      disabled: option.disabled,
      label: option.label || option.textContent?.trim() || option.value,
      selected: option.selected,
      value: option.value,
    }));
}

export function selectTitle(selectElement: HTMLSelectElement) {
  const labelElement = selectElement.closest("label") ?? selectElement.labels?.[0] ?? null;
  const labelText = labelElement?.querySelector(".ui-label")?.textContent || (labelElement && !labelElement.contains(selectElement) ? labelElement.textContent : "") || "";
  return labelText.trim() || selectElement.getAttribute("aria-label") || selectElement.name || L("选择", "Select");
}

export function targetSelectElement(event: Event): HTMLSelectElement | null {
  const target = event.target;
  if (!(target instanceof Element)) {
    return null;
  }
  const selectElement = target.closest("select");
  return selectElement instanceof HTMLSelectElement ? selectElement : null;
}

export function applyChosenOption(selectElement: HTMLSelectElement | null, option: AndroidSelectOption, closeFn: () => void) {
  if (!selectElement || option.disabled) {
    return;
  }
  selectElement.value = option.value;
  selectElement.dispatchEvent(new Event("input", { bubbles: true }));
  selectElement.dispatchEvent(new Event("change", { bubbles: true }));
  closeFn();
}
