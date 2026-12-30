import { formatByteSize } from "../../app/labels";
import { L } from "../../i18n";
import "./directoryPicker.css";

export interface WebUIFileEntry {
  is_dir: boolean;
  name: string;
  path: string;
  size: number;
}

export interface WebUIFileList {
  entries: WebUIFileEntry[];
  path: string;
  roots: string[];
}

export interface WebUIPickerResult {
  deduplicated?: boolean;
  display_name?: string;
  file_name?: string;
  path: string;
  sha256?: string;
  size?: number;
  verified?: boolean;
}

export type WebUIFileListFetcher = (path: string) => Promise<WebUIFileList>;

export interface WebUIBrowseOptions {
  allowFiles?: boolean;
  fetchList: WebUIFileListFetcher;
  onUploadFile?: (onStatus: (text: string) => void, signal?: AbortSignal) => Promise<WebUIPickerResult | null>;
  startPath?: string;
  title?: string;
}

function parentPathOf(path: string): string {
  const trimmed = path.replace(/[\\/]+$/, "");
  if (!trimmed) {
    return "";
  }
  const match = trimmed.match(/^(.+)([\\/])[^\\/]*$/);
  if (!match) {
    return "";
  }
  const [, prefix, sep] = match;
  if (/^[A-Za-z]:$/.test(prefix)) {
    return `${prefix}${sep}`;
  }
  return prefix;
}

// WebUI 服务端文件/目录选择器：DOM 用标准 createElement 组装，样式全部走
// directoryPicker.css 的 class（无内联 style.cssText）。
// 目录列表与可选的本地文件上传均由调用方注入（webui adapter 带令牌与哈希校验）。
export async function browseWebUIPath(options: WebUIBrowseOptions): Promise<WebUIPickerResult | null> {
  const { allowFiles = false, fetchList, onUploadFile, startPath = "", title } = options;

  const overlay = document.createElement("div");
  overlay.className = "cfst-dir-picker";
  const panel = document.createElement("div");
  panel.className = "cfst-dir-picker__panel";
  panel.setAttribute?.("role", "dialog");
  panel.setAttribute?.("aria-modal", "true");

  const header = document.createElement("div");
  header.className = "cfst-dir-picker__header";
  const dialogTitle = title || (allowFiles ? L("选择服务端文件", "Select Server File") : L("选择服务端目录", "Select Server Directory"));
  header.textContent = dialogTitle;
  panel.setAttribute?.("aria-label", dialogTitle);

  const pathRow = document.createElement("div");
  pathRow.className = "cfst-dir-picker__path-row";
  const input = document.createElement("input");
  input.className = "cfst-dir-picker__input";
  input.type = "text";
  const goButton = document.createElement("button");
  goButton.type = "button";
  goButton.className = "cfst-dir-picker__go";
  goButton.textContent = L("打开", "Open");
  pathRow.append(input, goButton);

  const roots = document.createElement("div");
  roots.className = "cfst-dir-picker__roots";

  const list = document.createElement("div");
  list.className = "cfst-dir-picker__list";

  const statusBar = document.createElement("div");
  statusBar.className = "cfst-dir-picker__status";
  statusBar.hidden = true;

  const actionRow = document.createElement("div");
  actionRow.className = "cfst-dir-picker__actions";
  const parentButton = document.createElement("button");
  parentButton.type = "button";
  parentButton.className = "cfst-dir-picker__secondary";
  parentButton.textContent = L("上一级", "Up");

  const uploadButton = onUploadFile ? document.createElement("button") : null;
  if (uploadButton) {
    uploadButton.type = "button";
    uploadButton.className = "cfst-dir-picker__upload";
    uploadButton.textContent = L("上传本地文件", "Upload Local File");
  }

  const spacer = document.createElement("span");
  spacer.className = "cfst-dir-picker__spacer";
  const cancelButton = document.createElement("button");
  cancelButton.type = "button";
  cancelButton.className = "cfst-dir-picker__secondary";
  cancelButton.textContent = L("取消", "Cancel");
  const chooseButton = document.createElement("button");
  chooseButton.type = "button";
  chooseButton.className = "cfst-dir-picker__choose";
  chooseButton.textContent = allowFiles ? L("选择文件", "Select File") : L("选择当前目录", "Select Directory");

  if (uploadButton) {
    actionRow.append(parentButton, uploadButton, spacer, cancelButton, chooseButton);
  } else {
    actionRow.append(parentButton, spacer, cancelButton, chooseButton);
  }

  panel.append(header, pathRow, roots, list, statusBar, actionRow);
  overlay.appendChild(panel);
  document.body.appendChild(overlay);

  let currentPath = startPath || "";
  let selectedEntry: WebUIFileEntry | null = null;
  let busy = false;
  let renderRequestSeq = 0;
  let uploadAbortController: AbortController | null = null;
  let rootButtons: HTMLButtonElement[] = [];
  let entryButtons: Array<{ button: HTMLButtonElement; selectable: boolean }> = [];
  const entryKindByPath = new Map<string, boolean>();
  const defaultCancelText = L("取消", "Cancel");

  const setStatus = (text: string, isError = false) => {
    if (!text) {
      statusBar.hidden = true;
      statusBar.textContent = "";
      statusBar.className = "cfst-dir-picker__status";
      return;
    }
    statusBar.hidden = false;
    statusBar.textContent = text;
    statusBar.className = isError ? "cfst-dir-picker__status cfst-dir-picker__status--error" : "cfst-dir-picker__status";
  };

  const setBusy = (next: boolean) => {
    busy = next;
    input.disabled = next;
    goButton.disabled = next;
    parentButton.disabled = next;
    chooseButton.disabled = next;
    cancelButton.disabled = false;
    cancelButton.textContent = next ? L("中止上传", "Abort Upload") : defaultCancelText;
    if (uploadButton) {
      uploadButton.disabled = next;
    }
    rootButtons.forEach((btn) => {
      btn.disabled = next;
    });
    entryButtons.forEach(({ button, selectable }) => {
      button.disabled = next || !selectable;
    });
  };

  const fetchWithFallback = async (target: string): Promise<{ data: WebUIFileList; fallbackFrom: string }> => {
    try {
      return { data: await fetchList(target), fallbackFrom: "" };
    } catch (error) {
      if (!allowFiles || !target) {
        throw error;
      }
      const parent = parentPathOf(target);
      if (parent && parent !== target) {
        try {
          return { data: await fetchList(parent), fallbackFrom: target };
        } catch {
          // Fall through to allowed root listing.
        }
      }
      return { data: await fetchList(""), fallbackFrom: target };
    }
  };

  const updateRowSelection = (selectedRow: HTMLButtonElement | null) => {
    const rows = list.querySelectorAll?.(".cfst-dir-picker__entry--selected");
    if (rows) {
      rows.forEach((row) => row.classList.remove("cfst-dir-picker__entry--selected"));
    }
    if (selectedRow) {
      selectedRow.classList.add("cfst-dir-picker__entry--selected");
    }
  };

  const render = async (path: string, allowFallback = false) => {
    const requestSeq = ++renderRequestSeq;
    const hadEntries = list.children.length > 0;
    const prevPath = currentPath;
    if (!hadEntries) {
      list.textContent = L("正在读取目录...", "Loading directory...");
    } else {
      setStatus(L("正在读取目录...", "Loading directory..."));
    }
    let data: WebUIFileList;
    let fallbackFrom = "";
    try {
      if (allowFallback) {
        const result = await fetchWithFallback(path);
        data = result.data;
        fallbackFrom = result.fallbackFrom;
      } else {
        data = await fetchList(path);
      }
    } catch (error) {
      if (requestSeq !== renderRequestSeq) {
        return;
      }
      const message = error instanceof Error ? error.message : L("读取目录失败。", "Failed to read directory.");
      if (hadEntries && prevPath) {
        input.value = prevPath;
        setStatus(message, true);
        return;
      }
      list.textContent = message;
      setStatus(message, true);
      return;
    }
    if (requestSeq !== renderRequestSeq) {
      return;
    }
    selectedEntry = null;
    entryKindByPath.clear();
    rootButtons = [];
    entryButtons = [];
    currentPath = data.path;
    input.value = currentPath;
    roots.replaceChildren();
    data.roots.forEach((root) => {
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = root;
      button.className = "cfst-dir-picker__root";
      button.disabled = busy;
      button.onclick = () => {
        if (!busy) {
          void render(root);
        }
      };
      rootButtons.push(button);
      roots.appendChild(button);
    });
    list.replaceChildren();
    data.entries.forEach((entry) => {
      entryKindByPath.set(entry.path, entry.is_dir);
      const row = document.createElement("button");
      row.type = "button";
      const selectable = entry.is_dir || allowFiles;
      row.disabled = busy || !selectable;
      row.textContent = entry.is_dir ? `[D] ${entry.name}` : `[F] ${entry.name} (${formatByteSize(entry.size)})`;
      if (entry.is_dir) {
        row.className = "cfst-dir-picker__entry cfst-dir-picker__entry--dir";
      } else {
        row.className = allowFiles ? "cfst-dir-picker__entry cfst-dir-picker__entry--file cfst-dir-picker__entry--selectable" : "cfst-dir-picker__entry cfst-dir-picker__entry--file";
      }
      row.ondblclick = () => {
        if (busy) {
          return;
        }
        if (entry.is_dir) {
          void render(entry.path);
          return;
        }
        if (allowFiles) {
          close({ path: entry.path, display_name: entry.name, file_name: entry.name, size: entry.size });
        }
      };
      row.onclick = () => {
        if (busy) {
          return;
        }
        if (entry.is_dir) {
          selectedEntry = null;
          updateRowSelection(null);
          input.value = entry.path;
          setStatus(allowFiles ? L("双击文件夹可进入该目录，请选择具体文件。", "Double-click a folder to open it; select a file to continue.") : "");
          return;
        }
        if (allowFiles) {
          selectedEntry = entry;
          updateRowSelection(row);
          input.value = entry.path;
          setStatus("");
        }
      };
      entryButtons.push({ button: row, selectable });
      list.appendChild(row);
    });
    if (data.entries.length === 0) {
      list.textContent = L("目录为空。", "Directory is empty.");
    }
    if (fallbackFrom) {
      setStatus(L("原路径不可访问，已回退到：{path}", "Previous path is unavailable; opened: {path}", { path: data.path }));
    } else {
      setStatus("");
    }
  };

  let resolvePromise: (value: WebUIPickerResult | null) => void = () => {};
  const handleKeyDown = (event: KeyboardEvent) => {
    if (event.key === "Escape") {
      event.preventDefault?.();
      if (busy && uploadAbortController) {
        uploadAbortController.abort();
        return;
      }
      close(null);
    }
  };
  const close = (value: WebUIPickerResult | null) => {
    renderRequestSeq += 1;
    uploadAbortController?.abort();
    uploadAbortController = null;
    if (typeof window !== "undefined") {
      window.removeEventListener?.("keydown", handleKeyDown);
    }
    overlay.remove();
    resolvePromise(value);
  };

  const navigateToInput = () => {
    if (!busy) {
      void render(input.value);
    }
  };

  return new Promise<WebUIPickerResult | null>((resolve) => {
    resolvePromise = resolve;
    if (typeof window !== "undefined") {
      window.addEventListener?.("keydown", handleKeyDown);
    }
    overlay.onclick = (event) => {
      if (event?.target === overlay && !busy) {
        close(null);
      }
    };
    input.onkeydown = (event) => {
      if (event?.key === "Enter") {
        event.preventDefault?.();
        navigateToInput();
      }
    };
    goButton.onclick = navigateToInput;
    parentButton.onclick = () => {
      if (busy) {
        return;
      }
      const parent = parentPathOf(currentPath) || currentPath;
      void render(parent);
    };
    if (uploadButton && onUploadFile) {
      uploadButton.onclick = () => {
        if (busy) {
          return;
        }
        const controller = typeof AbortController === "function" ? new AbortController() : null;
        uploadAbortController = controller;
        setBusy(true);
        setStatus(L("正在等待选择本地文件...", "Waiting for local file selection..."));
        void onUploadFile((text) => setStatus(text), controller?.signal)
          .then((uploaded) => {
            if (uploadAbortController !== controller) {
              return;
            }
            uploadAbortController = null;
            if (uploaded) {
              close(uploaded);
              return;
            }
            setStatus("");
            setBusy(false);
          })
          .catch((error) => {
            if (uploadAbortController !== controller) {
              return;
            }
            uploadAbortController = null;
            setBusy(false);
            if (controller?.signal.aborted || (error instanceof Error && error.name === "AbortError")) {
              setStatus(L("已中止上传。", "Upload aborted."));
              return;
            }
            setStatus(error instanceof Error ? error.message : L("上传文件失败。", "Failed to upload file."), true);
          });
      };
    }
    cancelButton.onclick = () => {
      if (busy) {
        uploadAbortController?.abort();
        uploadAbortController = null;
        setBusy(false);
        setStatus(L("已中止上传。", "Upload aborted."));
        return;
      }
      close(null);
    };
    chooseButton.onclick = () => {
      if (busy) {
        return;
      }
      const chosen = (input.value || (allowFiles ? "" : currentPath)).trim();
      if (allowFiles) {
        if (!chosen || chosen === currentPath || entryKindByPath.get(chosen) === true) {
          setStatus(L("请选择一个服务端文件（双击文件夹可进入），或点击“上传本地文件”。", 'Select a server file (double-click a folder to open it), or click "Upload Local File".'), true);
          return;
        }
        close({
          path: chosen,
          display_name: selectedEntry?.path === chosen ? selectedEntry.name : undefined,
          file_name: selectedEntry?.path === chosen ? selectedEntry.name : undefined,
          size: selectedEntry?.path === chosen ? selectedEntry.size : undefined,
        });
        return;
      }
      close({ path: chosen });
    };
    void render(currentPath, allowFiles);
    input.focus?.();
  });
}

export async function browseWebUIDirectory(startPath: string, title: string, fetchList: WebUIFileListFetcher): Promise<string | null> {
  const result = await browseWebUIPath({ allowFiles: false, fetchList, startPath, title });
  return result?.path ?? null;
}
