#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 2 ]]; then
  echo "usage: $0 <mobileapi.aar> <apk> [apk...]" >&2
  exit 2
fi

AAR_PATH="$1"
shift

CACHE_HOME="${XDG_CACHE_HOME:-${HOME:-/tmp}/.cache}"
SDK_DIR="${ANDROID_SDK_ROOT:-${ANDROID_HOME:-$CACHE_HOME/cfst-gui/android-toolchain/android-sdk}}"
NDK_DIR="${ANDROID_NDK_HOME:-$SDK_DIR/ndk/30.0.16248370}"

require_file() {
  local path="$1"
  local message="$2"
  if [[ ! -f "$path" ]]; then
    echo "$message: $path" >&2
    exit 1
  fi
}

find_tool() {
  local base_dir="$1"
  local tool_name="$2"
  local selection="$3"
  local tool_path

  case "$selection" in
    first)
      tool_path="$(find "$base_dir" \( -type f -o -type l \) \( -name "$tool_name" -o -name "$tool_name.exe" \) | sort | head -n 1)"
      ;;
    last)
      tool_path="$(find "$base_dir" \( -type f -o -type l \) \( -name "$tool_name" -o -name "$tool_name.exe" \) | sort | tail -n 1)"
      ;;
    *)
      echo "unsupported tool selection: $selection" >&2
      exit 1
      ;;
  esac

  if [[ -z "$tool_path" || ! -x "$tool_path" ]]; then
    echo "required tool not found: $tool_name under $base_dir" >&2
    exit 1
  fi

  printf '%s\n' "$tool_path"
}

require_file "$AAR_PATH" "Android AAR not found"
for apk_path in "$@"; do
  require_file "$apk_path" "Android APK not found"
done

READELF_BIN="$(find_tool "$NDK_DIR/toolchains/llvm/prebuilt" llvm-readelf first)"
ZIPALIGN_BIN="$(find_tool "$SDK_DIR/build-tools" zipalign last)"

TMP_DIR="$(mktemp -d)"
cleanup() {
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

check_elf_16k_alignment() {
  local so_path="$1"
  require_file "$so_path" "Android JNI library missing"
  if ! "$READELF_BIN" -l "$so_path" | awk '
    function hex_to_dec(s,    i, c, v, n) {
      gsub(/^0[xX]/, "", s)
      n = 0
      for (i = 1; i <= length(s); i++) {
        c = tolower(substr(s, i, 1))
        v = index("0123456789abcdef", c) - 1
        if (v < 0) return -1
        n = n * 16 + v
      }
      return n
    }
    /^[[:space:]]*LOAD[[:space:]]/ {
      loads++
      align = hex_to_dec($NF)
      if (align < 16384 || align % 16384 != 0) {
        bad = 1
        printf "ELF LOAD segment is not 16KB aligned (%s): %s\n", $NF, $0 > "/dev/stderr"
      }
    }
    END {
      if (loads == 0 || bad) exit 1
    }
  '; then
    echo "ELF LOAD segment 16KB alignment check failed: $so_path" >&2
    "$READELF_BIN" -l "$so_path" | sed -n '1,40p' >&2
    exit 1
  fi
}

unzip -q "$AAR_PATH" "jni/arm64-v8a/libgojni.so" -d "$TMP_DIR"
# shellcheck disable=SC2043
for abi in arm64-v8a; do
  so_path="$TMP_DIR/jni/$abi/libgojni.so"
  check_elf_16k_alignment "$so_path"
done

apk_idx=0
for apk_path in "$@"; do
  "$ZIPALIGN_BIN" -c -P 16 -v 4 "$apk_path" >/dev/null
  apk_idx=$((apk_idx + 1))
  apk_so_dir="$TMP_DIR/apk_$apk_idx"
  mkdir -p "$apk_so_dir"
  unzip -q "$apk_path" "lib/*/*.so" -d "$apk_so_dir"
  found_so=0
  while IFS= read -r -d '' apk_so; do
    found_so=1
    check_elf_16k_alignment "$apk_so"
  done < <(find "$apk_so_dir/lib" -type f -name '*.so' -print0 | sort -z)
  if [[ "$found_so" -eq 0 ]]; then
    echo "Android APK contains no native .so libraries under lib/: $apk_path" >&2
    exit 1
  fi
done

echo "Android 16KB page alignment verified for AAR and APK(s)."
