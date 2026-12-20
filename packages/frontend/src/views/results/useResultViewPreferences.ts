import { computed, ref, watch } from "vue";
import { type ColoCountryFormat, readColoCountryFormat, saveColoCountryFormat } from "../../lib/results/coloCountry";
import { readResultDisplayColumns, saveResultDisplayColumns, type ResultDisplayColumns } from "../../lib/results/columns";
import { normalizeCopyFormatOptions, readResultCopySettings, type ResultCopyFormatOptions } from "../../lib/results/copy";
import { L } from "../../lib/i18n";
import { optionLabel } from "./helpers";

export function useResultViewPreferences() {
  const countryFormatOptions = computed<Array<{ label: string; value: ColoCountryFormat }>>(() => [
    { label: L("国家名称", "Country Name"), value: "name" },
    { label: L("地区代码", "Region Code"), value: "code" },
  ]);
  // 国家列的显示口径是纯展示偏好，跟着浏览器配置走，不进后端配置。
  const countryFormat = ref<ColoCountryFormat>(readColoCountryFormat());
  watch(countryFormat, (value) => saveColoCountryFormat(value));
  const copyFormat = ref<ResultCopyFormatOptions>(normalizeCopyFormatOptions(readResultCopySettings()));
  const displayColumns = ref<ResultDisplayColumns>(readResultDisplayColumns());
  watch(displayColumns, (value) => saveResultDisplayColumns(value), { deep: true });
  const countryFormatLabel = computed(() => optionLabel(countryFormatOptions.value, countryFormat.value));
  const countryFormatHint = computed(() => L("切换国家/地区显示格式（当前：{format}）", "Switch country/region display format (current: {format})", { format: countryFormatLabel.value }));
  function cycleCountryFormat() {
    countryFormat.value = countryFormat.value === "name" ? "code" : "name";
  }
  return {
    copyFormat,
    countryFormat,
    countryFormatHint,
    countryFormatOptions,
    cycleCountryFormat,
    displayColumns,
  };
}
